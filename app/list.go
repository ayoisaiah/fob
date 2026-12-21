package app

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/vault"
)

var flagJSON = newJSONFlag()

func newJSONFlag() *cli.BoolFlag {
	return &cli.BoolFlag{
		Name:  "json",
		Usage: "Output as JSON",
	}
}

func newListCmd() *cli.Command {
	return &cli.Command{
		Name:    "ls",
		Aliases: []string{"list"},
		Usage:   "List stored authenticators",
		Flags:   []cli.Flag{newJSONFlag()},
		Action:  listAction,
	}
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

func newVaultCmd() *cli.Command {
	return &cli.Command{
		Name:  "vault",
		Usage: "Manage vaults, passwords, and keychain unlock",
		Commands: []*cli.Command{
			{
				Name:   "list",
				Usage:  "List available vaults",
				Flags:  []cli.Flag{newJSONFlag()},
				Action: vaultListAction,
			},
			newPasswdCmd(),
			newKeychainCmd(),
		},
	}
}

func vaultListAction(_ context.Context, cmd *cli.Command) error {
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
}
