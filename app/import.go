package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
)

var importCmd = cli.Command{
	Name:      "import",
	Usage:     localize.T("cmd.import.usage"),
	ArgsUsage: "FILE | -",
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:    "format",
			Aliases: []string{"f"},
			Value:   string(config.FormatAuto),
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
	},
	Action: importAction,
}

func importAction(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 1 {
		return errors.New("expected one backup file or - for stdin")
	}

	format, err := config.ParseBackupFormat(cmd.String("format"), true)
	if err != nil {
		return err
	}

	input := cmd.Root().Reader
	if path := cmd.Args().First(); path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()

		input = f
	}

	data, err := io.ReadAll(input)
	if err != nil {
		return err
	}

	var (
		entries []config.NewOpts
		skipped int
	)

	if (format == config.FormatAuto || format == config.FormatFob) && vault.HasVaultMagic(data) {
		entries, skipped, err = vault.UnmarshalEncryptedBackup(data, func() (string, error) {
			return vault.GetBackupPassword(false)
		})
	} else {
		entries, skipped, err = config.ParseBackupWithOptions(data, format, config.BackupParseOpts{
			Password: func() (string, error) {
				return vault.GetBackupPassword(false)
			},
		})
	}

	if err != nil {
		return err
	}

	skipDuplicates := cmd.Bool("skip-duplicates")

	if cmd.Bool("dry-run") {
		preview := vault.Vault{Items: make(map[string]vault.Item)}

		res, err := preview.StageImportWithOptions(entries, skipDuplicates)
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

	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	if _, err := config.EnsureConfigFile(cfg.Paths.Config); err != nil {
		return err
	}

	path := cfg.Paths.Vault

	v, err := openOrCreateVault(cmd, path)
	if err != nil {
		return err
	}

	res, err := v.StageImportWithOptions(entries, skipDuplicates)
	if err != nil {
		return err
	}

	if res.Imported > 0 {
		if err := v.Save(); err != nil {
			return err
		}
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
}
