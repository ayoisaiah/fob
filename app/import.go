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
	"github.com/ayoisaiah/fob/internal/backup"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otpauth"
	"github.com/ayoisaiah/fob/internal/vault"
)

var importCmd = cli.Command{
	Name:      "import",
	Usage:     localize.T("cmd.import.usage"),
	ArgsUsage: "FILE... | -",
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:    "format",
			Aliases: []string{"f"},
			Value:   backup.FormatAuto,
			Usage:   "Backup format (auto, otpauth, stratum, aegis, 2fas, google, bitwarden, fob)",
		},
		&cli.BoolFlag{
			Name:  "skip-duplicates",
			Usage: "Skip accounts whose label or secret already exists",
		},
		&cli.BoolFlag{
			Name:  "dry-run",
			Usage: "Validate the backup without opening your vault",
		},
		&cli.BoolFlag{
			Name:  "compare",
			Usage: "Compare --dry-run entries against the vault (opens vault read-only)",
		},
		&cli.BoolFlag{
			Name:    "interactive",
			Aliases: []string{"i"},
			Usage:   "Interactively select accounts to import",
		},
	},
	Action: importAction,
}

func readImportData(cmd *cli.Command) ([]byte, error) {
	args := cmd.Args().Slice()
	if len(args) == 0 {
		return nil, errors.New("expected one or more backup files or - for stdin")
	}

	if len(args) == 1 {
		var (
			data []byte
			err  error
		)

		if args[0] == "-" {
			data, err = io.ReadAll(cmd.Root().Reader)
		} else {
			data, err = os.ReadFile(args[0])
		}

		if err != nil {
			return nil, err
		}

		if otpauth.IsImageData(data) {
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

		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}

		if !otpauth.IsImageData(data) {
			return nil, fmt.Errorf("multiple files are only supported for QR code images: %s", path)
		}

		text, err := otpauth.DecodeQRText(data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}

		lines = append(lines, text)
	}

	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

func importAction(_ context.Context, cmd *cli.Command) error {
	if cmd.Bool("compare") && !cmd.Bool("dry-run") {
		return errors.New("--compare requires --dry-run")
	}

	format, err := backup.Lookup(cmd.String("format"), true)
	if err != nil {
		return err
	}

	data, err := readImportData(cmd)
	if err != nil {
		return err
	}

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
			fmt.Fprintln(cmd.Writer, "Import cancelled.")
			return nil
		}

		if len(entries) == 0 {
			fmt.Fprintln(cmd.Writer, "No accounts selected; nothing imported.")
			return nil
		}
	}

	skipDuplicates := cmd.Bool("skip-duplicates")

	if cmd.Bool("dry-run") {
		if cmd.Bool("compare") {
			return withVault(cmd, false, func(_ *config.Config, v *vault.Vault) error {
				diff, err := v.CompareImport(entries)
				if err != nil {
					return err
				}

				printImportDiff(cmd.Writer, &diff, skipped)

				return nil
			})
		}

		res, err := vault.PreviewImport(entries, skipDuplicates)
		if err != nil {
			return err
		}

		if res.Duplicates > 0 {
			fmt.Fprintf(
				cmd.Writer,
				"Validated %d TOTP accounts, skipped %d duplicates, %d non-TOTP entries. Vault not opened.\n",
				res.Imported,
				res.Duplicates,
				skipped,
			)
		} else {
			fmt.Fprintf(cmd.Writer, "Validated %d TOTP accounts, skipped %d non-TOTP entries. Vault not opened.\n", res.Imported, skipped)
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
				cmd.Writer,
				"Imported %d TOTP accounts, skipped %d duplicates, %d non-TOTP entries.\n",
				res.Imported,
				res.Duplicates,
				skipped,
			)
		} else {
			fmt.Fprintf(cmd.Writer, "Imported %d TOTP accounts, skipped %d non-TOTP entries.\n", res.Imported, skipped)
		}

		return nil
	})
}
