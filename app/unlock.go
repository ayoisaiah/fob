package app

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"charm.land/huh/v2"
	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/vault"
)

const maxPasswordFileBytes = 4096

func readPasswordFromFlags(cmd *cli.Command) (pass string, set bool, err error) {
	if cmd == nil {
		return "", false, nil
	}

	filePath := cmd.String("password-file")
	fromFile := cmd.IsSet("password-file") || filePath != ""
	fromStdin := cmd.Bool("password-stdin")

	if fromFile && fromStdin {
		return "", false, errPassFileConflict
	}

	if fromFile {
		pass, err = readPasswordFile(filePath)
		return pass, true, err
	}

	if fromStdin {
		var r io.Reader = os.Stdin
		if root := cmd.Root(); root != nil && root.Reader != nil {
			r = root.Reader
		}

		pass, err = readPasswordLine(r, "stdin")

		return pass, true, err
	}

	return "", false, nil
}

func readPasswordFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open password file: %w", err)
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return "", fmt.Errorf("stat password file: %w", err)
	}

	if err := checkPasswordFilePermissions(path, info); err != nil {
		return "", err
	}

	return readPasswordLine(io.LimitReader(f, maxPasswordFileBytes+1), "password file")
}

func readPasswordLine(r io.Reader, source string) (string, error) {
	scanner := bufio.NewScanner(r)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return "", fmt.Errorf("read password from %s: %w", source, err)
		}

		return "", fmt.Errorf("password from %s is empty", source)
	}

	line := scanner.Text()
	if len(line) > maxPasswordFileBytes {
		return "", fmt.Errorf("password from %s exceeds maximum length", source)
	}

	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", fmt.Errorf("password from %s is empty", source)
	}

	return line, nil
}

// newKeychain returns the keychain backend used by CLI commands.
var newKeychain = vault.DefaultKeychain

type vaultOptions struct {
	create       bool
	skipKeychain bool
	allowMissing bool
}

// withVault loads config, opens (or creates) the vault, always locks it on exit,
// and invokes fn. When allowMissing is true and the vault does not exist, fn
// receives a nil *vault.Vault.
func withVault(
	cmd *cli.Command,
	opts vaultOptions,
	fn func(*config.Config, *vault.Vault) error,
) error {
	cfg, err := resolveConfig(cmd)
	if err != nil {
		return err
	}

	if !opts.create {
		_, statErr := os.Stat(cfg.Paths.Vault)
		switch {
		case errors.Is(statErr, os.ErrNotExist):
			if opts.allowMissing {
				return fn(cfg, nil)
			}

			return errNoVault(cfg.VaultName)
		case statErr != nil:
			return statErr
		}
	}

	var v *vault.Vault

	switch {
	case opts.create:
		v, err = openOrCreateVault(cmd, cfg.Paths.Vault, cmd.Bool("password"))
	case opts.skipKeychain:
		v, err = openVaultSkippingKeychain(cmd, cfg.Paths.Vault)
	default:
		v, err = openVault(cmd, cfg.Paths.Vault, cmd.Bool("password"))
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

// tryNonInteractiveUnlock tries FOB_PASS and then keychain unless usePassword is true.
// It returns errNeedPassword when interactive password entry is needed.
func tryNonInteractiveUnlock(
	path string,
	usePassword bool,
	openKC func(string) (*vault.Vault, error),
) (*vault.Vault, error) {
	if usePassword {
		return nil, errNeedPassword
	}

	if envPass := os.Getenv("FOB_PASS"); envPass != "" {
		// A wrong explicit password must never fall back to the keychain.
		return vault.OpenExisting(path, envPass)
	}

	if openKC == nil {
		openKC = func(p string) (*vault.Vault, error) {
			return vault.OpenWithKeychain(p, newKeychain())
		}
	}

	v, err := openKC(path)
	if err == nil {
		return v, nil
	}

	if errors.Is(err, vault.ErrNotFobVault) ||
		errors.Is(err, vault.ErrCorruptVault) ||
		errors.Is(err, vault.ErrKeychainTimeout) {
		return nil, err
	}

	return nil, errNeedPassword
}

// openVault unlocks an existing vault using the unlock order:
// 1. --password-file or --password-stdin, if set.
// 2. --password, if set (prompts interactively, bypassing FOB_PASS and keychain).
// 3. FOB_PASS, if set.
// 4. Keychain slots.
// 5. Prompt for the password (only on an interactive terminal).
func openVault(cmd *cli.Command, path string, usePassword bool) (*vault.Vault, error) {
	return openVaultMode(cmd, path, usePassword, usePassword)
}

func openVaultSkippingKeychain(cmd *cli.Command, path string) (*vault.Vault, error) {
	return openVaultMode(cmd, path, true, cmd != nil && cmd.Bool("password"))
}

func openVaultMode(
	cmd *cli.Command,
	path string,
	skipKeychain, promptOnly bool,
) (*vault.Vault, error) {
	if pass, set, err := readPasswordFromFlags(cmd); err != nil {
		return nil, err
	} else if set {
		return vault.OpenExisting(path, pass)
	}

	if !promptOnly {
		if skipKeychain {
			if envPass := os.Getenv("FOB_PASS"); envPass != "" {
				return vault.OpenExisting(path, envPass)
			}
		} else {
			v, err := tryNonInteractiveUnlock(path, false, nil)

			timedOut := errors.Is(err, vault.ErrKeychainTimeout)
			if !errors.Is(err, errNeedPassword) && !timedOut {
				return v, err
			}

			if timedOut && !isTerminal(os.Stdin) {
				return nil, err
			}
		}
	}

	pass, err := getMasterPassword(false, promptOnly)
	if err != nil {
		return nil, err
	}

	return vault.OpenExisting(path, pass)
}

// openOrCreateVault opens an existing vault using openVault or initializes a new one.
func openOrCreateVault(cmd *cli.Command, path string, usePassword bool) (*vault.Vault, error) {
	if vault.Exists(path) {
		return openVault(cmd, path, usePassword)
	}

	if err := config.EnsureVaultDir(filepath.Dir(path)); err != nil {
		return nil, err
	}

	if pass, set, err := readPasswordFromFlags(cmd); err != nil {
		return nil, err
	} else if set {
		return vault.NewVault(path, pass)
	}

	pass, err := getMasterPassword(true, usePassword)
	if err != nil {
		return nil, err
	}

	return vault.NewVault(path, pass)
}
