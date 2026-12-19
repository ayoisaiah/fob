package app

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
)

var flagJSON = &cli.BoolFlag{
	Name:  "json",
	Usage: "Output as JSON",
}

var listCmd = cli.Command{
	Name:    "ls",
	Aliases: []string{"list"},
	Usage:   localize.T("cmd.ls.usage"),
	Flags:   []cli.Flag{flagJSON},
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

	v, err := openVault(cmd, cfg.Paths.Vault)
	if err != nil {
		return err
	}
	defer v.Lock()

	items := v.List()
	if cmd.Bool("json") {
		return printListJSON(cmd.Writer, items)
	}

	if len(items) == 0 {
		fmt.Fprintf(
			cmd.ErrWriter,
			"Vault is empty. Run '%s' to add an authenticator.\n",
			enrollmentCommand(cfg.VaultName),
		)

		return nil
	}

	printList(cmd.Writer, items)

	return nil
}

var vaultsCmd = cli.Command{
	Name:  "vaults",
	Usage: localize.T("cmd.vaults.usage"),
	Flags: []cli.Flag{flagJSON},
	Action: func(_ context.Context, cmd *cli.Command) error {
		names, err := config.VaultNames()
		if err != nil {
			return err
		}

		if cmd.Bool("json") {
			if names == nil {
				names = []string{}
			}

			return writeJSON(cmd.Writer, names)
		}

		for _, name := range names {
			if _, err := fmt.Fprintln(cmd.Writer, name); err != nil {
				return err
			}
		}

		return nil
	},
}
