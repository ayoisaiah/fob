package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/backup"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/otpauth"
	"github.com/ayoisaiah/fob/internal/vault"
)

var errImportCancelled = errors.New("import cancelled")

func newImportCmd() *cli.Command {
	return &cli.Command{
		Name:      "import",
		Category:  categoryBackups,
		Usage:     "Import authenticators from a backup file or QR image",
		ArgsUsage: "FILE... | -",
		Description: "Examples:\n" +
			"  fob import backup.fob\n" +
			"  fob import --compare --json backup.json\n" +
			"  fob import qr1.png qr2.jpg",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "format",
				Aliases: []string{"F"},
				Value:   backup.FormatAuto,
				Usage:   fmt.Sprintf("Backup format (%s)", backup.FormatList(true)),
			},
			&cli.BoolFlag{
				Name:  "skip-duplicates",
				Usage: "Skip accounts whose label or secret already exists",
			},
			&cli.BoolFlag{
				Name:  "dry-run",
				Usage: "Validate the backup without modifying your vault",
			},
			&cli.BoolFlag{
				Name:  "compare",
				Usage: "Compare entries against the vault without modifying it (implies --dry-run)",
			},
			&cli.BoolFlag{
				Name:    "interactive",
				Aliases: []string{"i"},
				Usage:   "Interactively select accounts to import",
			},
			newJSONFlag(),
		},
		Action: importAction,
	}
}

const maxImportBytes = 32 << 20 // 32 MiB

func readBounded(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}

	if int64(len(data)) > limit {
		clear(data)
		return nil, fmt.Errorf("input exceeds maximum size of %d bytes", limit)
	}

	return data, nil
}

func readBoundedFile(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	return readBounded(f, limit)
}

func readImportData(cmd *cli.Command) ([]byte, error) {
	args := cmd.Args().Slice()
	if len(args) == 0 {
		return nil, apperr.WithExitCode(
			exitUsage,
			errors.New("expected one or more backup files or - for stdin"),
		)
	}

	if len(args) == 1 {
		var (
			data []byte
			err  error
		)

		if args[0] == "-" {
			if cmd.Bool("password-stdin") {
				return nil, apperr.WithExitCode(
					exitUsage,
					errors.New(
						"--password-stdin cannot be used when reading import data from stdin (-)",
					),
				)
			}

			data, err = readBounded(cmd.Root().Reader, maxImportBytes)
		} else {
			data, err = readBoundedFile(args[0], maxImportBytes)
		}

		if err != nil {
			return nil, err
		}

		if otpauth.IsImageData(data) {
			defer clear(data)

			text, err := otpauth.DecodeQRText(data)
			if err != nil {
				return nil, err
			}

			return []byte(text + "\n"), nil
		}

		return data, nil
	}

	lines := make([]string, 0, len(args))
	for _, path := range args {
		if path == "-" {
			return nil, errors.New("stdin (-) cannot be combined with multiple files")
		}

		data, err := readBoundedFile(path, maxImportBytes)
		if err != nil {
			return nil, err
		}

		if !otpauth.IsImageData(data) {
			clear(data)
			return nil, fmt.Errorf("multiple files are only supported for QR code images: %s", path)
		}

		text, err := otpauth.DecodeQRText(data)
		clear(data)

		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}

		lines = append(lines, text)
	}

	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

func importAction(_ context.Context, cmd *cli.Command) error {
	compare := cmd.Bool("compare")
	dryRun := cmd.Bool("dry-run") || compare
	jsonOut := cmd.Bool("json")

	if jsonOut && !dryRun {
		return apperr.WithExitCode(
			exitUsage,
			errors.New("--json is only supported with --dry-run or --compare"),
		)
	}

	format, err := backup.Lookup(cmd.String("format"), true)
	if err != nil {
		return err
	}

	data, err := readImportData(cmd)
	if err != nil {
		return err
	}
	// Best-effort clear of the raw backup/URI buffer; Go strings and parser copies may persist.
	defer clear(data)

	password := func() (string, error) { return vault.GetBackupPassword(false) }

	var (
		entries []account.Entry
		skipped int
	)

	err = vault.ErrNotFobVault
	if format.Name == backup.FormatAuto || format.Name == backup.FormatFob {
		entries, skipped, err = vault.UnmarshalEncryptedBackup(data, password)
	}

	if errors.Is(err, vault.ErrNotFobVault) {
		entries, skipped, err = backup.Parse(data, format.Name, password)
	}

	if err != nil {
		return err
	}

	if cmd.Bool("interactive") {
		var cancelled bool

		entries, cancelled, err = selectEntries(
			entries,
			"Select accounts to import",
			"import",
			true,
		)
		if err != nil {
			return err
		}

		if cancelled {
			return apperr.WithExitCode(exitCancelled, errImportCancelled)
		}

		if len(entries) == 0 {
			fmt.Fprintln(cmd.ErrWriter, "No accounts selected; nothing imported.")
			return nil
		}
	}

	skipDuplicates := cmd.Bool("skip-duplicates")

	if dryRun {
		if compare {
			return withVault(cmd, false, func(_ *config.Config, v *vault.Vault) error {
				diff, err := v.CompareImport(entries)
				if err != nil {
					return err
				}

				if jsonOut {
					return printImportDiffJSON(cmd.Writer, &diff, skipped)
				}

				printImportDiff(cmd.ErrWriter, &diff, skipped)

				return nil
			})
		}

		res, err := vault.PreviewImport(entries, skipDuplicates)
		if err != nil {
			return err
		}

		if jsonOut {
			return writeJSON(cmd.Writer, importDryRunJSON{
				Validated:  res.Imported,
				Duplicates: res.Duplicates,
				Skipped:    skipped,
			})
		}

		if res.Duplicates > 0 {
			fmt.Fprintf(
				cmd.ErrWriter,
				"Validated %d OTP accounts, skipped %d duplicates, %d unsupported entries. Vault not opened.\n",
				res.Imported,
				res.Duplicates,
				skipped,
			)
		} else {
			fmt.Fprintf(
				cmd.ErrWriter,
				"Validated %d OTP accounts, skipped %d unsupported entries. Vault not opened.\n",
				res.Imported,
				skipped,
			)
		}

		return nil
	}

	return withVault(cmd, true, func(_ *config.Config, v *vault.Vault) error {
		res, err := v.Import(entries, skipDuplicates)
		if err != nil {
			return err
		}

		if res.Duplicates > 0 {
			fmt.Fprintf(
				cmd.ErrWriter,
				"Imported %d OTP accounts, skipped %d duplicates, %d unsupported entries.\n",
				res.Imported,
				res.Duplicates,
				skipped,
			)
		} else {
			fmt.Fprintf(
				cmd.ErrWriter,
				"Imported %d OTP accounts, skipped %d unsupported entries.\n",
				res.Imported,
				skipped,
			)
		}

		return nil
	})
}
