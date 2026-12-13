package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
	"github.com/urfave/cli/v3"
)

var importCmd = cli.Command{
	Name:      "import",
	Usage:     "Import TOTP accounts from plaintext otpauth URLs or Authenticator Pro JSON",
	ArgsUsage: "FILE | -",
	Flags:     []cli.Flag{&cli.BoolFlag{Name: "dry-run", Usage: "Validate the backup without opening your vault"}},
	Action:    importAction,
}

func importAction(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 1 {
		return errors.New("expected one backup file or - for stdin")
	}

	var input = cmd.Root().Reader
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

	entries, skipped, err := config.ParseBackup(data)
	if err != nil {
		return err
	}

	if cmd.Bool("dry-run") {
		preview := vault.Vault{Items: make(map[string]vault.Item)}
		if err := preview.StageImport(entries); err != nil {
			return err
		}

		fmt.Fprintf(cmd.Writer, "Validated %d TOTP accounts, skipped %d non-TOTP entries. Vault not opened.\n", len(entries), skipped)

		return nil
	}

	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	path := cfg.Paths.Vault

	password, err := vault.GetMasterPassword(!vault.Exists(path))
	if err != nil {
		return err
	}

	v, err := vault.Load(path, password)
	if err != nil {
		return err
	}

	if err := v.StageImport(entries); err != nil {
		return err
	}

	if err := v.Save(); err != nil {
		return err
	}

	fmt.Fprintf(cmd.Writer, "Imported %d TOTP accounts, skipped %d non-TOTP entries.\n", len(entries), skipped)

	return nil
}
