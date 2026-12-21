package vault

import (
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/crypto/argon2"
)

// EnvWithoutSecrets returns env without fob's password environment variables.
func EnvWithoutSecrets(env []string) []string {
	out := make([]string, 0, len(env))

	for _, kv := range env {
		if strings.HasPrefix(kv, "FOB_PASS=") ||
			strings.HasPrefix(kv, "FOB_NEW_PASS=") ||
			strings.HasPrefix(kv, "FOB_BACKUP_PASS=") {
			continue
		}

		out = append(out, kv)
	}

	return out
}

const (
	defaultArgonTime    uint32 = 3
	defaultArgonMemory  uint32 = 64 * 1024 // 64 MiB in KiB
	defaultArgonThreads uint8  = 4
	defaultKeyLen       uint32 = 32 // AES-256
	defaultSaltLen             = 16

	minArgonTime    uint32 = 1
	maxArgonTime    uint32 = 10
	minArgonMemory  uint32 = 19 * 1024   // 19 MiB in KiB
	maxArgonMemory  uint32 = 1024 * 1024 // 1 GiB in KiB
	minArgonThreads uint8  = 1
	maxArgonThreads uint8  = 16

	maxBackupArgonTime   uint32 = 4
	maxBackupArgonMemory uint32 = 256 * 1024 // 256 MiB in KiB

	minSaltLen = 16
	maxSaltLen = 64
)

type argon2Params struct {
	Time    uint32
	Memory  uint32
	Threads uint8
}

func defaultArgon2Params() argon2Params {
	return argon2Params{
		Time:    defaultArgonTime,
		Memory:  defaultArgonMemory,
		Threads: defaultArgonThreads,
	}
}

func validateArgon2Params(p argon2Params) error {
	if p.Time < minArgonTime || p.Time > maxArgonTime {
		return fmt.Errorf("%w: invalid kdf time parameter", ErrCorruptVault)
	}

	if p.Memory < minArgonMemory || p.Memory > maxArgonMemory {
		return fmt.Errorf("%w: invalid kdf memory parameter", ErrCorruptVault)
	}

	if p.Threads < minArgonThreads || p.Threads > maxArgonThreads {
		return fmt.Errorf("%w: invalid kdf threads parameter", ErrCorruptVault)
	}

	return nil
}

func validateBackupArgon2Params(p argon2Params) error {
	if err := validateArgon2Params(p); err != nil {
		return err
	}

	if p.Time > maxBackupArgonTime || p.Memory > maxBackupArgonMemory {
		return fmt.Errorf("%w: encrypted backup kdf parameters exceed safe limit", ErrCorruptVault)
	}

	return nil
}

func generateSalt() ([]byte, error) {
	return generateRandomBytes(defaultSaltLen, "salt")
}

func generateRandomBytes(n int, label string) ([]byte, error) {
	buf := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return nil, fmt.Errorf("failed to generate %s: %w", label, err)
	}

	return buf, nil
}

func generateID(label string) ([idLen]byte, error) {
	var id [idLen]byte
	if _, err := io.ReadFull(rand.Reader, id[:]); err != nil {
		return [idLen]byte{}, fmt.Errorf("failed to generate %s: %w", label, err)
	}

	return id, nil
}

func deriveArgon2idKey(password string, salt []byte, p argon2Params) []byte {
	return argon2.IDKey(
		[]byte(password),
		salt,
		p.Time,
		p.Memory,
		p.Threads,
		defaultKeyLen,
	)
}

// Exists reports whether a vault file already exists at path.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
