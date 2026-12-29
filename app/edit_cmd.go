package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
)

func newEditCmd() *cli.Command {
	return &cli.Command{
		Name:      "edit",
		Category:  categoryAccounts,
		Usage:     "Change an authenticator's OTP settings",
		ArgsUsage: argsUsageQuery,
		Flags:     append(otpFlags(), newYesFlag()),
		Action:    editAction,
	}
}

func editAction(_ context.Context, cmd *cli.Command) error {
	query := strings.TrimSpace(cmd.Args().First())
	if cmd.Args().Len() != 1 || query == "" ||
		!slices.ContainsFunc(
			[]string{"type", "counter", "pin", "digits", "period", "algo"},
			cmd.IsSet,
		) {
		return errEditUsage
	}

	return withVault(cmd, vaultOptions{}, func(_ *config.Config, v *vault.Vault) error {
		item, err := resolveTargetItem(v, query)
		if err != nil {
			return err
		}

		if err := applyOTPFlags(cmd, &item); err != nil {
			return err
		}

		if err := item.Normalize(); err != nil {
			return err
		}

		if !cmd.Bool(flagYesName) {
			ok, err := confirm(
				cmd.ErrWriter,
				"Change OTP settings for "+item.Label()+"?",
				localize.T("tui.edit.otp_warning"),
				"Save",
				errEditNonInteractive,
			)
			if err != nil {
				return err
			}

			if !ok {
				return errEditCancelled
			}
		}

		if _, err := v.Update(item.Label(), item); err != nil {
			return err
		}

		fmt.Fprintln(cmd.ErrWriter, "Updated", item.Label())

		return nil
	})
}

func entryForType(original *account.Entry, typ account.Type) account.Entry {
	item := *original
	if typ != original.EffectiveType() {
		if account.SchemeFor(typ).FixedAlgo != "" ||
			account.SchemeFor(original.EffectiveType()).FixedAlgo != "" {
			item.Algorithm = ""
			item.Digits = 0
		}

		item.Type = typ
		item.Period = 0
		item.Counter = 0
		item.PIN = ""
		item.ApplyDefaults()
	}

	return item
}
