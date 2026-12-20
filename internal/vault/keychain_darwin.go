//go:build darwin

package vault

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const (
	securityBin     = "/usr/bin/security"
	keychainService = "fob"
)

type osKeychain struct{}

// Set stores the hex-encoded key via `security -i` on stdin so the secret is
// never passed as a command-line argument.
func (osKeychain) Set(account string, key []byte) error {
	line := fmt.Sprintf(
		"add-generic-password -U -s %s -a %s -w %s\n",
		keychainService,
		account,
		hex.EncodeToString(key),
	)

	cmd := exec.Command(securityBin, "-i")
	cmd.Env = EnvWithoutSecrets(os.Environ())
	cmd.Stdin = strings.NewReader(line)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %w", ErrKeychainUnavailable, err)
	}

	if stderr.Len() > 0 {
		msg := strings.ToLower(stderr.String())
		if strings.Contains(msg, "error") || strings.Contains(msg, "denied") {
			return ErrKeychainUnavailable
		}
	}

	return nil
}

func (osKeychain) Get(account string) ([]byte, error) {
	cmd := exec.Command(
		securityBin,
		"find-generic-password",
		"-s", keychainService,
		"-a", account,
		"-w",
	)
	cmd.Env = EnvWithoutSecrets(os.Environ())

	out, err := cmd.Output()
	if err != nil {
		const itemNotFound = 44 // security exits with the low byte of errSecItemNotFound.

		if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == itemNotFound {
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
	cmd := exec.Command(
		securityBin,
		"delete-generic-password",
		"-s", keychainService,
		"-a", account,
	)
	cmd.Env = EnvWithoutSecrets(os.Environ())

	if err := cmd.Run(); err != nil {
		return ErrKeychainUnavailable
	}

	return nil
}
