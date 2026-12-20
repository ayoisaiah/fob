package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
)

var (
	errRenameUsage = errors.New(
		"specify the current and new authenticator names (e.g. 'fob mv github:work github:personal')",
	)
	errMoveVaultUsage = errors.New(
		"specify an authenticator to move (e.g. 'fob mv github:work --to-vault work')",
	)
	errSameVault   = errors.New("source and destination vaults are the same")
	errEmptyIssuer = errors.New("issuer cannot be empty")
)

var mvCmd = cli.Command{
	Name:      "mv",
	Aliases:   []string{"rename"},
	Usage:     localize.T("cmd.mv.usage"),
	ArgsUsage: "[<issuer>[:<account>]] [<new-issuer>[:<new-account>]]",
	Flags: []cli.Flag{
		&cli.StringFlag{
			Name:  "to-vault",
			Usage: "Move the authenticator to another vault",
		},
	},
	Action: mvAction,
}

func parseAccountLabel(raw string) (issuer, acct string, err error) {
	trimmed := strings.TrimSpace(raw)
	if before, after, found := strings.Cut(trimmed, ":"); found {
		issuer = strings.TrimSpace(before)
		acct = strings.TrimSpace(after)
	} else {
		issuer = trimmed
	}

	if issuer == "" {
		return "", "", errEmptyIssuer
	}

	return issuer, acct, nil
}

func mvAction(_ context.Context, cmd *cli.Command) error {
	if cmd.IsSet("to-vault") {
		return moveToVault(cmd, strings.TrimSpace(cmd.String("to-vault")))
	}

	const expectedArgs = 2
	if cmd.Args().Len() != expectedArgs {
		return errRenameUsage
	}

	oldQuery := strings.TrimSpace(cmd.Args().Get(0))
	newQuery := strings.TrimSpace(cmd.Args().Get(1))

	if oldQuery == "" || newQuery == "" {
		return errRenameUsage
	}

	newIssuer, newAccount, err := parseAccountLabel(newQuery)
	if err != nil {
		return err
	}

	return withVault(cmd, false, func(_ *config.Config, v *vault.Vault) error {
		target, err := resolveTargetItem(v, oldQuery)
		if err != nil {
			return err
		}

		updated := target
		updated.Issuer = newIssuer
		updated.Account = newAccount

		renamed, err := v.Update(target.Label(), updated)
		if err != nil {
			return err
		}

		printRenamed(cmd.Writer, target.Label(), renamed.Label())

		return nil
	})
}

func moveToVault(cmd *cli.Command, toVault string) error {
	if toVault == "" || cmd.Args().Len() > 1 {
		return errMoveVaultUsage
	}

	dstCfg, err := config.Load(toVault)
	if err != nil {
		return err
	}

	return withVault(cmd, false, func(srcCfg *config.Config, src *vault.Vault) error {
		if dstCfg.VaultName == srcCfg.VaultName {
			return errSameVault
		}

		var targets []account.Entry

		if cmd.Args().Len() == 0 {
			items := src.List()
			if len(items) == 0 {
				return errors.New("vault contains no accounts to move")
			}

			var cancelled bool

			targets, cancelled, err = selectEntries(
				items,
				"Select accounts to move to "+dstCfg.VaultName,
				"move",
				false,
			)
			if err != nil {
				return err
			}

			if cancelled {
				fmt.Fprintln(cmd.Writer, "Move cancelled.")
				return nil
			}

			if len(targets) == 0 {
				fmt.Fprintln(cmd.Writer, "No accounts selected; nothing moved.")
				return nil
			}
		} else {
			query := strings.TrimSpace(cmd.Args().First())
			if query == "" {
				return errMoveVaultUsage
			}

			target, resolveErr := resolveTargetItem(src, query)
			if resolveErr != nil {
				return resolveErr
			}

			targets = []account.Entry{target}
		}

		dst, err := openOrCreateVault(cmd, dstCfg.Paths.Vault)
		if err != nil {
			return err
		}
		defer dst.Lock()

		// Save the entire batch to destination before removing anything from source.
		if _, err := dst.Import(targets, false); err != nil {
			return err
		}

		for i := range targets {
			label := targets[i].Label()
			if err := src.Remove(label); err != nil {
				return fmt.Errorf(
					"copied '%s' to vault '%s', but failed to remove from '%s': %w",
					label,
					dstCfg.VaultName,
					srcCfg.VaultName,
					err,
				)
			}

			printMoved(cmd.Writer, label, srcCfg.VaultName, dstCfg.VaultName)
		}

		return nil
	})
}
