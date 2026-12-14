package app

import (
	"context"
	"errors"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/report"
)

var passwdCmd = cli.Command{
	Name:    "passwd",
	Aliases: []string{"password", "change-password"},
	Usage:   localize.T("cmd.passwd.usage"),
	Action:  passwdAction,
}

func passwdAction(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Present() {
		return errors.New("passwd takes no arguments (use --vault <name> to select a vault)")
	}

	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault.Fmt(enrollmentCommand(cfg.VaultName))
	}

	currentPass, err := vault.GetMasterPassword(false)
	if err != nil {
		return err
	}

	v, err := vault.OpenExisting(cfg.Paths.Vault, currentPass)
	if err != nil {
		return err
	}

	newPass, err := vault.GetNewMasterPassword()
	if err != nil {
		return err
	}

	if err := v.ChangePassword(newPass); err != nil {
		return err
	}

	report.PrintPasswordChanged(cmd.Writer, cfg.VaultName)

	return nil
}
