package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/config"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/backup"
	"github.com/ayoisaiah/fob/internal/vault"
)

var errExportCancelled = errors.New("export cancelled")

func newExportCmd() *cli.Command {
	return &cli.Command{
		Name:      "export",
		Category:  categoryBackups,
		Usage:     "Export authenticators in a backup format",
		ArgsUsage: "[<issuer>[:<account>] ...]",
		Description: "Examples:\n" +
			"  fob export --output backup.fob\n" +
			"  fob export -F aegis --unencrypted --yes --output aegis.json github",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "format",
				Aliases: []string{"F"},
				Value:   backup.FormatFob,
				Usage:   fmt.Sprintf("Export format (%s)", backup.FormatList(false)),
			},
			&cli.StringFlag{
				Name:    "output",
				Aliases: []string{"o"},
				Usage:   "Write export to a file instead of stdout",
			},
			newYesFlag(),
			&cli.BoolFlag{
				Name:  "unencrypted",
				Usage: "Export unencrypted plaintext secrets (when supported by the format)",
			},
			&cli.BoolFlag{
				Name:  flagForceName,
				Usage: "Allow overwriting an existing output file",
			},
		},
		Action: exportAction,
	}
}

func exportAction(_ context.Context, cmd *cli.Command) error {
	format, err := backup.Lookup(cmd.String("format"), false)
	if err != nil {
		return err
	}

	encrypt := format.SupportsEncryption() && !cmd.Bool("unencrypted")

	outPath := cmd.String("output")
	toFile := outPath != "" && outPath != "-"

	if !toFile {
		if err := validateExportTerminal(cmd, &format, encrypt); err != nil {
			return err
		}
	}

	return withVault(cmd, false, func(cfg *config.Config, v *vault.Vault) error {
		if toFile {
			reserved, err := cfg.IsVaultPath(outPath)
			if err != nil {
				return fmt.Errorf("check export destination: %w", err)
			}

			if reserved {
				return errors.New("refusing to export to a vault file")
			}
		}

		items, err := selectExportItems(v, cmd.Args().Slice())
		if err != nil {
			return err
		}

		if len(items) == 0 {
			return errors.New("vault contains no accounts to export")
		}

		force := cmd.Bool(flagForceName)
		yes := cmd.Bool(flagYesName)

		overwrite := false

		if toFile {
			info, err := os.Lstat(outPath)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}

			if err == nil && info.IsDir() {
				return fmt.Errorf("export destination %q is a directory", outPath)
			}

			overwrite = err == nil
		}

		needOverwriteConfirm := overwrite && !force
		needPlaintextConfirm := !encrypt && !yes

		if needOverwriteConfirm || needPlaintextConfirm {
			confirmed, err := confirmExport(
				cmd,
				outPath,
				len(items),
				&format,
				needOverwriteConfirm,
				encrypt,
				needPlaintextConfirm,
			)
			if err != nil {
				return err
			}

			if !confirmed {
				return apperr.WithExitCode(exitCancelled, errExportCancelled)
			}
		}

		data, err := serializeExport(items, &format, encrypt)
		if err != nil {
			return err
		}

		if toFile {
			if err := writeExport(outPath, data, overwrite); err != nil {
				return err
			}

			fmt.Fprintf(
				cmd.ErrWriter,
				"Exported %d OTP accounts to %s (%s).\n",
				len(items),
				outPath,
				format.Name,
			)

			return nil
		}

		_, err = cmd.Writer.Write(data)

		return err
	})
}

func selectExportItems(v *vault.Vault, queries []string) ([]account.Entry, error) {
	if len(queries) == 0 {
		return v.List(), nil
	}

	seen := make(map[string]struct{})

	var selected []account.Entry

	for _, raw := range queries {
		query := strings.TrimSpace(raw)
		if query == "" {
			continue
		}

		matches := v.Find(query)
		if len(matches) == 0 {
			return nil, errServiceNotFound(query)
		}

		for i := range matches {
			label := matches[i].Label()
			if _, ok := seen[label]; ok {
				continue
			}

			seen[label] = struct{}{}

			selected = append(selected, matches[i])
		}
	}

	slices.SortFunc(selected, func(a, b account.Entry) int {
		return cmp.Compare(a.Label(), b.Label())
	})

	return selected, nil
}

func writeExport(path string, data []byte, overwrite bool) error {
	// Only authorized replacements need a temporary file and atomic rename.
	dest := path
	if overwrite {
		dest = filepath.Join(filepath.Dir(path), ".fob-export-"+rand.Text())
	}

	file, err := createExportFile(dest)
	if err != nil {
		return err
	}

	_, writeErr := file.Write(data)

	err = errors.Join(writeErr, file.Close())
	if err == nil && overwrite {
		err = os.Rename(dest, path)
	}

	if err != nil {
		return errors.Join(err, os.Remove(dest))
	}

	return nil
}

func validateExportTerminal(cmd *cli.Command, format *backup.Format, encrypt bool) error {
	f, ok := cmd.Writer.(*os.File)
	if !ok || !isTerminal(f) {
		return nil
	}

	if encrypt && (format.Name == backup.FormatFob || format.Name == backup.FormatAndOTP) {
		return fmt.Errorf(
			"refusing to write binary encrypted %s export to a terminal; pass --output <file> or redirect stdout",
			format.Name,
		)
	}

	if !encrypt && !cmd.Bool(flagForceName) {
		return apperr.WithExitCode(
			exitUsage,
			errors.New(
				"refusing to write plaintext secrets to a terminal; pass --output <file>, redirect stdout, or use --force",
			),
		)
	}

	return nil
}

func serializeExport(
	entries []account.Entry,
	format *backup.Format,
	encrypt bool,
) ([]byte, error) {
	if !encrypt {
		return backup.Write(entries, format.Name)
	}

	backupPass, err := getBackupPassword(true)
	if err != nil {
		return nil, err
	}

	return backup.Encrypt(entries, format.Name, backupPass)
}

func confirmExport(
	cmd *cli.Command,
	outPath string,
	count int,
	format *backup.Format,
	overwrite, encrypt, needPlaintext bool,
) (bool, error) {
	title := fmt.Sprintf("Export %d unencrypted OTP secrets as %s?", count, format.Name)
	desc := reportTheme().warn.Render("⚠ Anyone with this output can generate your 2FA codes.")
	nonInteractiveErr := apperr.WithExitCode(
		exitUsage,
		errors.New(
			"refusing to export plaintext secrets without confirmation in non-interactive mode (use --yes)",
		),
	)

	if overwrite {
		if needPlaintext {
			nonInteractiveErr = apperr.WithExitCode(
				exitUsage,
				fmt.Errorf(
					"refusing to overwrite %q with unencrypted secrets without confirmation (use --yes --force)",
					outPath,
				),
			)
		} else {
			nonInteractiveErr = apperr.WithExitCode(
				exitUsage,
				fmt.Errorf(
					"refusing to overwrite %q without confirmation (use --force)",
					outPath,
				),
			)
		}

		if encrypt {
			title = fmt.Sprintf(
				"Overwrite %q with %d encrypted TOTP secrets (%s)?",
				outPath,
				count,
				format.Name,
			)
			desc = ""
		} else {
			title = fmt.Sprintf(
				"Overwrite %q with %d unencrypted OTP secrets (%s)?",
				outPath,
				count,
				format.Name,
			)
		}
	}

	return confirm(cmd.ErrWriter, title, desc, "Export", nonInteractiveErr)
}
