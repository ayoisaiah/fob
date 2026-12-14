package app

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
	"github.com/ayoisaiah/fob/report"
)

var listCmd = cli.Command{
	Name:    "ls",
	Aliases: []string{"list"},
	Usage:   localize.T("cmd.ls.usage"),
	Action:  listAction,
}

func listAction(_ context.Context, cmd *cli.Command) error {
	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	if !vault.Exists(cfg.Paths.Vault) {
		fmt.Fprintf(
			cmd.ErrWriter,
			"No vault found. Run '%s' to add an authenticator.\n",
			enrollmentCommand(cfg.VaultName),
		)

		return nil
	}

	pass, err := vault.GetMasterPassword(false)
	if err != nil {
		return err
	}

	v, err := vault.Load(cfg.Paths.Vault, pass)
	if err != nil {
		return err
	}

	items := v.List()
	if len(items) == 0 {
		fmt.Fprintf(
			cmd.ErrWriter,
			"Vault is empty. Run '%s' to add an authenticator.\n",
			enrollmentCommand(cfg.VaultName),
		)

		return nil
	}

	report.PrintList(cmd.Writer, items)

	return nil
}

var vaultsCmd = cli.Command{
	Name:  "vaults",
	Usage: localize.T("cmd.vaults.usage"),
	Action: func(_ context.Context, cmd *cli.Command) error {
		names, err := config.VaultNames()
		if err != nil {
			return err
		}

		for _, name := range names {
			if _, err := fmt.Fprintln(cmd.Writer, name); err != nil {
				return err
			}
		}

		return nil
	},
}
