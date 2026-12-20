package app

import (
	"errors"
	"io"
	"os"

	"charm.land/huh/v2"
	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
)

var flagPassword = &cli.BoolFlag{
	Name:  "password",
	Usage: localize.T("flag.password.usage"),
}

// newKeychain returns the keychain backend used by CLI commands.
var newKeychain = vault.DefaultKeychain

// withVault loads config, opens (or creates) the vault, always locks it on exit,
// and invokes fn. When create is false and the vault does not exist, it returns errNoVault.
func withVault(
	cmd *cli.Command,
	create bool,
	fn func(*config.Config, *vault.Vault) error,
) error {
	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	if create {
		if _, err := config.EnsureConfigFile(cfg.Paths.Config); err != nil {
			return err
		}
	} else if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault(cfg.VaultName)
	}

	var v *vault.Vault
	if create {
		v, err = openOrCreateVault(cmd, cfg.Paths.Vault)
	} else {
		v, err = openVault(cmd, cfg.Paths.Vault)
	}

	if err != nil {
		return err
	}

	defer v.Lock()

	return fn(cfg, v)
}

// confirm prompts for confirmation on interactive terminals.
// When stdin is not a terminal and nonInteractiveErr is non-nil, it returns nonInteractiveErr.
func confirm(
	w io.Writer,
	title, desc, yes string,
	nonInteractiveErr error,
) (bool, error) {
	if !isTerminal(os.Stdin) {
		if nonInteractiveErr != nil {
			return false, nonInteractiveErr
		}

		return false, nil
	}

	km := huh.NewDefaultKeyMap()
	km.Quit.SetKeys(keyCtrlC, keyEsc)
	km.Quit.SetHelp(keyEsc, "cancel")

	confirmed := false
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title(title).
				Description(desc).
				Affirmative(yes).
				Negative("Cancel").
				Value(&confirmed),
		),
	).WithKeyMap(km).WithTheme(huhTheme()).WithOutput(w)

	if err := form.Run(); err != nil {
		if errors.Is(err, huh.ErrUserAborted) {
			return false, nil
		}

		return false, err
	}

	return confirmed, nil
}

var errNeedPassword = errors.New("password required")

// tryNonInteractiveUnlock tries FOB_PASS and then keychain (unless usePassword is true).
// It returns errNeedPassword when interactive password entry is needed.
func tryNonInteractiveUnlock(
	path string,
	usePassword bool,
	openKC func(string) (*vault.Vault, error),
) (*vault.Vault, error) {
	if envPass := os.Getenv("FOB_PASS"); envPass != "" {
		v, err := vault.OpenExisting(path, envPass)
		if err == nil {
			return v, nil
		}

		// When FOB_PASS is set for CLI use, don't silently fall back to keychain on wrong password.
		return nil, err
	}

	if !usePassword {
		if openKC == nil {
			openKC = func(p string) (*vault.Vault, error) {
				return vault.OpenWithKeychain(p, newKeychain())
			}
		}

		v, err := openKC(path)
		if err == nil {
			return v, nil
		}

		if errors.Is(err, vault.ErrNotFobVault) || errors.Is(err, vault.ErrCorruptVault) {
			return nil, err
		}
	}

	return nil, errNeedPassword
}

// openVault unlocks an existing vault using the unlock order:
// 1. FOB_PASS, if set.
// 2. Keychain slots, unless --password is passed.
// 3. Prompt for the password.
func openVault(cmd *cli.Command, path string) (*vault.Vault, error) {
	v, err := tryNonInteractiveUnlock(path, cmd != nil && cmd.Bool("password"), nil)
	if !errors.Is(err, errNeedPassword) {
		return v, err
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
