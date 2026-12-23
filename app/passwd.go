package app

import (
	"context"
	"errors"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/vault"
)

func newPasswdCmd() *cli.Command {
	return &cli.Command{
		Name:   "passwd",
		Usage:  "Change the master password for a vault",
		Action: passwdAction,
	}
}

func passwdAction(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Present() {
		return apperr.WithExitCode(
			exitUsage,
			errors.New("passwd takes no arguments (use --vault <name> to select a vault)"),
		)
	}

	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault(cfg.VaultName)
	}

	v, err := openVault(cmd, cfg.Paths.Vault, true)
	if err != nil {
		return err
	}
	defer v.Lock()

	newPass, err := getNewMasterPassword()
	if err != nil {
		return err
	}

	res, err := v.ChangePassword(newPass, newKeychain())
	if err != nil {
		return err
	}

	printPasswordChanged(cmd.ErrWriter, cfg.VaultName, res)

	return nil
}
