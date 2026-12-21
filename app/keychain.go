package app

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/vault"
)

const (
	keychainCmdEnable  = "enable"
	keychainCmdDisable = "disable"
	keychainCmdStatus  = "status"
)

func newKeychainCmd() *cli.Command {
	return &cli.Command{
		Name:  "keychain",
		Usage: "Manage OS keychain unlock for a vault",
		Commands: []*cli.Command{
			{
				Name:   keychainCmdEnable,
				Usage:  "Enable automatic unlock with this keychain",
				Action: keychainAction,
			},
			{
				Name:   keychainCmdDisable,
				Usage:  "Disable automatic unlock (requires the current vault password)",
				Action: keychainAction,
			},
			{
				Name:   keychainCmdStatus,
				Usage:  "Check whether this keychain can unlock the vault",
				Flags:  []cli.Flag{newJSONFlag()},
				Action: keychainAction,
			},
		},
	}
}

func keychainAction(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Present() {
		return apperr.WithExitCode(
			exitUsage,
			fmt.Errorf(
				"keychain %s takes no arguments (use --vault <name> to select a vault)",
				cmd.Name,
			),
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
	case keychainCmdStatus:
		enabled, err := vault.KeychainEnabled(cfg.Paths.Vault, kc)
		if err != nil {
			return err
		}

		if cmd.Bool("json") {
			return writeJSON(cmd.Writer, keychainStatusJSON{
				Vault:   cfg.VaultName,
				Enabled: enabled,
			})
		}

		if !enabled {
			fmt.Fprintln(cmd.Writer, "Keychain unlock is disabled.")
			return nil
		}

		fmt.Fprintln(cmd.Writer, "Keychain unlock is enabled.")

	case keychainCmdEnable:
		return withVault(cmd, false, func(_ *config.Config, v *vault.Vault) error {
			fmt.Fprintln(
				cmd.ErrWriter,
				"Note: any program running as you can read the keychain key while your session is unlocked.",
			)

			if err := v.EnableKeychain(kc); err != nil {
				return err
			}

			fmt.Fprintln(cmd.ErrWriter, "Keychain unlock is enabled.")

			return nil
		})

	case keychainCmdDisable:
		v, err := openVaultWithPasswordCmd(cmd, cfg.Paths.Vault)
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

		fmt.Fprintln(cmd.ErrWriter, "Keychain unlock is disabled.")
	}

	return nil
}
