package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
)

func newKeychainCmd() *cli.Command {
	return &cli.Command{
		Name:  "keychain",
		Usage: localize.T("cmd.keychain.usage"),
		Commands: []*cli.Command{
			{
				Name:   "enable",
				Usage:  "Enable automatic unlock with this keychain",
				Action: keychainAction,
			},
			{
				Name:   "disable",
				Usage:  "Disable automatic unlock (requires the current vault password)",
				Action: keychainAction,
			},
			{
				Name:   "status",
				Usage:  "Check whether this keychain can unlock the vault",
				Action: keychainAction,
			},
		},
	}
}

func keychainAction(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Present() {
		return fmt.Errorf(
			"keychain %s takes no arguments (use --vault <name> to select a vault)",
			cmd.Name,
		)
	}

	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault(cfg.VaultName)
	}

	kc := newKeychain()

	switch cmd.Name {
	case "status":
		v, err := vault.OpenWithKeychain(cfg.Paths.Vault, kc)
		if errors.Is(err, vault.ErrKeychainDisabled) {
			fmt.Fprintln(cmd.Writer, "Keychain unlock is disabled.")
			return nil
		}

		if err != nil {
			return err
		}

		v.Lock()
		fmt.Fprintln(cmd.Writer, "Keychain unlock is enabled.")

	case "enable":
		return withVault(cmd, false, func(_ *config.Config, v *vault.Vault) error {
			fmt.Fprintln(
				cmd.ErrWriter,
				"Note: any program running as you can read the keychain key while your session is unlocked.",
			)

			if err := v.EnableKeychain(kc); err != nil {
				return err
			}

			fmt.Fprintln(cmd.Writer, "Keychain unlock is enabled.")

			return nil
		})

	case "disable":
		v, err := openVaultWithPassword(cfg.Paths.Vault)
		if err != nil {
			return err
		}
		defer v.Lock()

		changed, err := v.DisableKeychain(kc)
		if err != nil {
			if !changed {
				return err
			}

			fmt.Fprintf(cmd.ErrWriter, "warning: %v\n", err)
		}

		fmt.Fprintln(cmd.Writer, "Keychain unlock is disabled.")
	}

	return nil
}
