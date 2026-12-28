package app

import (
	"context"

	"github.com/urfave/cli/v3"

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

	cfg, err := resolveConfig(cmd)
	if err != nil {
		return err
	}

	if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault(cfg.VaultName)
	}

	v, err := openVaultSkippingKeychain(cmd, cfg.Paths.Vault)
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
