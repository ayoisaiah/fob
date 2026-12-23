//go:build darwin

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
	securityBin       = "/usr/bin/security"
	keychainService   = "fob"
	macOSItemNotFound = 44 // security exits with the low byte of errSecItemNotFound.
)

type osKeychain struct {
	bin    string
	runner cmdRunner
}

func (k osKeychain) command() (bin string, runner cmdRunner) {
	bin = k.bin
	if bin == "" {
		bin = securityBin
	}

	return bin, k.runner
}

// Set stores the hex-encoded key via `security -i` on stdin so the secret is
// never passed as a command-line argument.
func (k osKeychain) Set(account string, key []byte) error {
	bin, runner := k.command()
	line := fmt.Sprintf(
		"add-generic-password -U -s %s -a %s -w %s\n",
		keychainService,
		account,
		hex.EncodeToString(key),
	)

	_, stderr, err := runner.run(bin, line, "-i")
	if errors.Is(err, ErrKeychainTimeout) {
		return err
	}

	if err != nil {
		return fmt.Errorf("%w: %w", ErrKeychainUnavailable, err)
	}

	if len(stderr) > 0 {
		msg := strings.ToLower(string(stderr))
		if strings.Contains(msg, "error") || strings.Contains(msg, "denied") {
			return ErrKeychainUnavailable
		}
	}

	return nil
}

func (k osKeychain) Get(account string) ([]byte, error) {
	bin, runner := k.command()

	out, _, err := runner.run(
		bin,
		"",
		"find-generic-password",
		"-s", keychainService,
		"-a", account,
		"-w",
	)
	if errors.Is(err, ErrKeychainTimeout) {
		return nil, err
	}

	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok &&
			exit.ExitCode() == macOSItemNotFound {
			return nil, os.ErrNotExist
		}

		return nil, ErrKeychainUnavailable
	}

	return decodeKeychainHex(out)
}

func (k osKeychain) Delete(account string) error {
	bin, runner := k.command()

	_, _, err := runner.run(
		bin,
		"",
		"delete-generic-password",
		"-s", keychainService,
		"-a", account,
	)
	if errors.Is(err, ErrKeychainTimeout) {
		return err
	}

	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok &&
			exit.ExitCode() == macOSItemNotFound {
			return nil
		}

		return ErrKeychainUnavailable
	}

	return nil
}
