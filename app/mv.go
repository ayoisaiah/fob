package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/vault"
)

var (
	errRenameUsage = apperr.WithExitCode(
		exitUsage,
		errors.New(
			"specify the current and new authenticator names (e.g. 'fob mv github:work github:personal')",
		),
	)
	errMoveVaultUsage = apperr.WithExitCode(
		exitUsage,
		errors.New("specify an authenticator to move (e.g. 'fob mv github:work --to-vault work')"),
	)
	errSameVault = apperr.WithExitCode(
		exitUsage,
		errors.New("source and destination vaults are the same"),
	)
	errEmptyIssuer   = apperr.WithExitCode(exitUsage, errors.New("issuer cannot be empty"))
	errMoveCancelled = errors.New("move cancelled")
)

func newMvCmd() *cli.Command {
	return &cli.Command{
		Name:      "mv",
		Aliases:   []string{"rename"},
		Category:  categoryAccounts,
		Usage:     "Rename an authenticator, or move one to another vault with --to-vault",
		ArgsUsage: "[<issuer>[:<account>]] [<new-issuer>[:<new-account>]]",
		Description: "Examples:\n" +
			"  fob mv github:work github:personal\n" +
			"  fob mv github:work --to-vault work",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "to-vault",
				Usage: "Move the authenticator to another vault instead of renaming it",
			},
		},
		Action: mvAction,
	}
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

		printRenamed(cmd.ErrWriter, target.Label(), renamed.Label())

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
		same, err := sameVaultFile(
			srcCfg.VaultName,
			srcCfg.Paths.Vault,
			dstCfg.VaultName,
			dstCfg.Paths.Vault,
		)
		if err != nil {
			return err
		}

		if same {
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
				return apperr.WithExitCode(exitCancelled, errMoveCancelled)
			}

			if len(targets) == 0 {
				fmt.Fprintln(cmd.ErrWriter, "No accounts selected; nothing moved.")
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

		// Never reuse the source password file or read its stdin twice.
		dst, err := openOrCreateVault(nil, dstCfg.Paths.Vault, cmd.Bool("password"))
		if err != nil {
			return err
		}
		defer dst.Lock()

		return executeMove(cmd.ErrWriter, srcCfg.VaultName, dstCfg.VaultName, src, dst, targets)
	})
}

func sameVaultFile(srcName, srcPath, dstName, dstPath string) (bool, error) {
	if srcName == dstName {
		return true, nil
	}

	if absSrc, err := filepath.Abs(srcPath); err == nil {
		if absDst, err := filepath.Abs(dstPath); err == nil &&
			filepath.Clean(absSrc) == filepath.Clean(absDst) {
			return true, nil
		}
	}

	srcInfo, srcErr := os.Stat(srcPath)
	if srcErr != nil {
		if errors.Is(srcErr, os.ErrNotExist) {
			return false, nil
		}

		return false, fmt.Errorf("stat source vault: %w", srcErr)
	}

	dstInfo, dstErr := os.Stat(dstPath)
	if dstErr != nil {
		if errors.Is(dstErr, os.ErrNotExist) {
			return false, nil
		}

		return false, fmt.Errorf("stat destination vault: %w", dstErr)
	}

	return os.SameFile(srcInfo, dstInfo), nil
}

func executeMove(
	w io.Writer,
	srcName, dstName string,
	src, dst *vault.Vault,
	targets []account.Entry,
) error {
	labels := make([]string, len(targets))
	for i := range targets {
		labels[i] = targets[i].Label()
	}

	// Verify source freshness before mutating destination so a stale-source
	// move aborts cleanly without leaving duplicates in both vaults.
	if err := src.CheckFresh(); err != nil {
		return err
	}

	// Save the entire batch to destination before removing anything from source.
	if _, err := dst.Import(targets, false); err != nil {
		return err
	}

	if err := src.RemoveBatch(labels); err != nil {
		return fmt.Errorf(
			"saved %d account(s) to vault '%s', but failed to remove from '%s'; "+
				"moved secrets now exist in both vaults until removed from '%s': %w",
			len(labels),
			dstName,
			srcName,
			srcName,
			err,
		)
	}

	for _, label := range labels {
		printMoved(w, label, srcName, dstName)
	}

	return nil
}
