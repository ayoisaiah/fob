package app

import (
	"bufio"
	"errors"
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

func wrapUnlockError(err error) error {
	if err == nil {
		return nil
	}

	if errors.Is(err, vault.ErrUnlockFailed) ||
		errors.Is(err, vault.ErrKeychainUnavailable) ||
		errors.Is(err, vault.ErrKeychainTimeout) {
		return wrapExitCode(exitUnlockFailed, err)
	}

	return err
}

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
		return "", errOpenPassFile.Wrap(err)
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return "", errStatPassFile.Wrap(err)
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
			return "", errReadPassFrom.Fmt(source).Wrap(err)
		}

		return "", errPassFromEmpty.Fmt(source)
	}

	line := scanner.Text()
	if len(line) > maxPasswordFileBytes {
		return "", errPassFromTooLong.Fmt(source)
	}

	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", errPassFromEmpty.Fmt(source)
	}

	return line, nil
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
	cfg, err := resolveConfig(cmd)
	if err != nil {
		return err
	}

	if !create && !vault.Exists(cfg.Paths.Vault) {
		return errNoVault(cfg.VaultName)
	}

	var v *vault.Vault
	if create {
		v, err = openOrCreateVault(cmd, cfg.Paths.Vault, cmd.Bool("password"))
	} else {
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
		v, err := vault.OpenExisting(path, pass)
		return v, wrapUnlockError(err)
	}

	if !promptOnly {
		if skipKeychain {
			if envPass := os.Getenv("FOB_PASS"); envPass != "" {
				v, err := vault.OpenExisting(path, envPass)
				return v, wrapUnlockError(err)
			}
		} else {
			v, err := tryNonInteractiveUnlock(path, false, nil)

			timedOut := errors.Is(err, vault.ErrKeychainTimeout)
			if !errors.Is(err, errNeedPassword) && !timedOut {
				return v, wrapUnlockError(err)
			}

			if timedOut && !isTerminal(os.Stdin) {
				return nil, wrapUnlockError(err)
			}
		}
	}

	pass, err := getMasterPassword(false, promptOnly)
	if err != nil {
		return nil, err
	}

	v, err := vault.OpenExisting(path, pass)

	return v, wrapUnlockError(err)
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
