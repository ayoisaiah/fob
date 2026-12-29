package app

import (
	"context"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/config"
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
		return errPasswdArgs
	}

	return withVault(
		cmd,
		vaultOptions{skipKeychain: true},
		func(cfg *config.Config, v *vault.Vault) error {
			newPass, err := getNewMasterPassword()
			if err != nil {
				return err
			}

			res, err := v.ChangePassword(newPass, newKeychain())
			if err != nil {
				return err
			}

			printPasswordChanged(cmd, cfg.VaultName, res)

			return nil
		},
	)
}
