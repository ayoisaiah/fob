//go:build linux

package vault

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	secretToolBin   = "secret-tool"
	keychainService = "fob"
)

type osKeychain struct {
	bin    string
	runner cmdRunner
}

func hasDBusSession() bool {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
		return true
	}

	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		return false
	}

	//nolint:gosec // XDG_RUNTIME_DIR is the standard session bus directory.
	_, err := os.Stat(filepath.Join(runtimeDir, "bus"))

	return err == nil
}

func (k osKeychain) command() (bin string, runner cmdRunner, ok bool) {
	if k.bin != "" {
		return k.bin, k.runner, true
	}

	if !hasDBusSession() {
		return "", cmdRunner{}, false
	}

	path, err := exec.LookPath(secretToolBin)
	if err != nil {
		return "", cmdRunner{}, false
	}

	return path, k.runner, true
}

func isSecretToolUnavailableErr(stderr []byte) bool {
	msg := strings.ToLower(string(stderr))
	for _, marker := range []string{
		"cannot autolaunch",
		"dbus",
		"connection refused",
		"failed to unlock",
		"no such interface",
		"service unknown",
		"secret service",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}

	return false
}

// Set stores the hex-encoded key via secret-tool on stdin so the secret is
// never passed as a command-line argument.
func (k osKeychain) Set(account string, key []byte) error {
	bin, runner, ok := k.command()
	if !ok {
		return ErrKeychainUnavailable
	}

	_, _, err := runner.run(
		bin,
		hex.EncodeToString(key),
		"store",
		"--label", "fob vault key",
		"service", keychainService,
		"account", account,
	)
	if errors.Is(err, ErrKeychainTimeout) {
		return err
	}

	if err != nil {
		return fmt.Errorf("%w: %w", ErrKeychainUnavailable, err)
	}

	return nil
}

func (k osKeychain) Get(account string) ([]byte, error) {
	bin, runner, ok := k.command()
	if !ok {
		return nil, ErrKeychainUnavailable
	}

	out, stderr, err := runner.run(
		bin,
		"",
		"lookup",
		"service", keychainService,
		"account", account,
	)
	if errors.Is(err, ErrKeychainTimeout) {
		return nil, err
	}

	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 &&
			!isSecretToolUnavailableErr(stderr) {
			return nil, os.ErrNotExist
		}

		return nil, ErrKeychainUnavailable
	}

	return decodeKeychainHex(out)
}

func (k osKeychain) Delete(account string) error {
	bin, runner, ok := k.command()
	if !ok {
		return ErrKeychainUnavailable
	}

	_, _, err := runner.run(
		bin,
		"",
		"clear",
		"service", keychainService,
		"account", account,
	)
	if errors.Is(err, ErrKeychainTimeout) {
		return err
	}

	if err != nil {
		return ErrKeychainUnavailable
	}

	return nil
}
