package app

import (
	"errors"
	"os"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
)

var flagPassword = &cli.BoolFlag{
	Name:  "password",
	Usage: localize.T("flag.password.usage"),
}

// newKeychain returns the keychain backend used by CLI commands.
var newKeychain = vault.DefaultKeychain

// openVault unlocks an existing vault using the unlock order:
// 1. FOB_PASS, if set.
// 2. Keychain slots, unless --password is passed.
// 3. Prompt for the password.
func openVault(cmd *cli.Command, path string) (*vault.Vault, error) {
	if envPass := os.Getenv("FOB_PASS"); envPass != "" {
		return vault.OpenExisting(path, envPass)
	}

	if cmd == nil || !cmd.Bool("password") {
		v, err := vault.OpenWithKeychain(path, newKeychain())
		if err == nil {
			return v, nil
		}

		if errors.Is(err, vault.ErrNotFobVault) ||
			errors.Is(err, vault.ErrCorruptVault) {
			return nil, err
		}
	}

	return openVaultWithPassword(path)
}

func openVaultWithPassword(path string) (*vault.Vault, error) {
	pass, err := vault.GetMasterPassword(false)
	if err != nil {
		return nil, err
	}

	return vault.OpenExisting(path, pass)
}

// openOrCreateVault opens an existing vault using openVault or initializes a new one.
func openOrCreateVault(cmd *cli.Command, path string) (*vault.Vault, error) {
	if vault.Exists(path) {
		return openVault(cmd, path)
	}

	pass, err := vault.GetMasterPassword(true)
	if err != nil {
		return nil, err
	}

	return vault.NewVault(path, pass)
}
