package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/vault"
)

var (
	errRemoveUsage = apperr.WithExitCode(
		exitUsage,
		errors.New("specify an authenticator to remove (e.g. 'fob rm github:work')"),
	)
	errRemoveCancelled = errors.New("removal cancelled")
)

func newRmCmd() *cli.Command {
	return &cli.Command{
		Name:      "rm",
		Aliases:   []string{"remove"},
		Category:  categoryAccounts,
		Usage:     "Remove an authenticator from the vault",
		ArgsUsage: "<issuer>[:<account>]",
		Flags: []cli.Flag{
			newYesFlag(),
		},
		Action: rmAction,
	}
}

func rmAction(_ context.Context, cmd *cli.Command) error {
	query := strings.TrimSpace(cmd.Args().First())
	if cmd.Args().Len() != 1 || query == "" {
		return errRemoveUsage
	}

	return withVault(cmd, false, func(_ *config.Config, v *vault.Vault) error {
		target, err := resolveTargetItem(v, query)
		if err != nil {
			return err
		}

		if !cmd.Bool(flagYesName) {
			confirmed, err := confirm(
				cmd.ErrWriter,
				fmt.Sprintf("Remove authenticator '%s'?", target.Label()),
				"This cannot be undone.",
				"Remove",
				apperr.WithExitCode(
					exitUsage,
					errors.New(
						"refusing to remove without confirmation in non-interactive mode (use --yes)",
					),
				),
			)
			if err != nil {
				return err
			}

			if !confirmed {
				return apperr.WithExitCode(exitCancelled, errRemoveCancelled)
			}
		}

		if err := v.Remove(target.Label()); err != nil {
			return err
		}

		printRemoved(cmd.ErrWriter, target.Label())

		return nil
	})
}

func ambiguousMatchError(query string, matches []account.Entry) error {
	labels := make([]string, len(matches))
	for i := range matches {
		labels[i] = matches[i].Label()
	}

	return errAmbiguousMatch(query, strings.Join(labels, ", "))
}

func resolveTargetItem(v *vault.Vault, query string) (account.Entry, error) {
	matches := v.Find(query)
	if len(matches) == 0 {
		return account.Entry{}, errServiceNotFound(query)
	}

	if len(matches) > 1 {
		return account.Entry{}, ambiguousMatchError(query, matches)
	}

	return matches[0], nil
}
