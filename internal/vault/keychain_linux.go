//go:build linux

package vault

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const (
	secretToolBin   = "secret-tool"
	keychainService = "fob"
)

type osKeychain struct{}

func secretToolAvailable() bool {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return false
	}

	_, err := exec.LookPath(secretToolBin)

	return err == nil
}

// Set stores the hex-encoded key via secret-tool on stdin so the secret is
// never passed as a command-line argument.
func (osKeychain) Set(account string, key []byte) error {
	if !secretToolAvailable() {
		return ErrKeychainUnavailable
	}

	cmd := exec.Command(
		secretToolBin,
		"store",
		"--label", "fob vault key",
		"service", keychainService,
		"account", account,
	)
	cmd.Env = EnvWithoutSecrets(os.Environ())
	cmd.Stdin = strings.NewReader(hex.EncodeToString(key))

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %w", ErrKeychainUnavailable, err)
	}

	return nil
}

func (osKeychain) Get(account string) ([]byte, error) {
	if !secretToolAvailable() {
		return nil, ErrKeychainUnavailable
	}

	cmd := exec.Command(
		secretToolBin,
		"lookup",
		"service", keychainService,
		"account", account,
	)
	cmd.Env = EnvWithoutSecrets(os.Environ())

	out, err := cmd.Output()
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 &&
			len(exit.Stderr) == 0 {
			return nil, os.ErrNotExist
		}

		return nil, ErrKeychainUnavailable
	}

	key, err := hex.DecodeString(strings.TrimSpace(string(out)))
	if err != nil {
		return nil, errors.New("invalid key format in keychain")
	}

	return key, nil
}

func (osKeychain) Delete(account string) error {
	if !secretToolAvailable() {
		return ErrKeychainUnavailable
	}

	cmd := exec.Command(
		secretToolBin,
		"clear",
		"service", keychainService,
		"account", account,
	)
	cmd.Env = EnvWithoutSecrets(os.Environ())

	if err := cmd.Run(); err != nil {
		return ErrKeychainUnavailable
	}

	return nil
}
