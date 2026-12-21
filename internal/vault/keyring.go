package vault

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"charm.land/huh/v2"
	"golang.org/x/crypto/argon2"
	"golang.org/x/term"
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

// GetMasterPassword retrieves the vault password from FOB_PASS or an
// interactive prompt. When creating is true, the user is asked to confirm
// the password.
func GetMasterPassword(creating bool) (string, error) {
	if envPass := os.Getenv("FOB_PASS"); envPass != "" {
		return envPass, nil
	}

	title := "🔒 Enter vault password"
	if creating {
		title = "🔒 Create vault password"
	}

	return promptPassword(
		title,
		"🔒 Confirm vault password",
		"--password-file, --password-stdin, or FOB_PASS",
		"vault password",
		creating,
	)
}

// GetNewMasterPassword retrieves a new vault password from FOB_NEW_PASS or an
// interactive confirmation prompt.
func GetNewMasterPassword() (string, error) {
	if envPass := os.Getenv("FOB_NEW_PASS"); envPass != "" {
		return envPass, nil
	}

	return promptPassword(
		"🔒 Enter new vault password",
		"🔒 Confirm new vault password",
		"FOB_NEW_PASS",
		"vault password",
		true,
	)
}

// GetBackupPassword retrieves a backup password from FOB_BACKUP_PASS or an
// interactive prompt. When creating is true, the user is asked to confirm
// the password.
func GetBackupPassword(creating bool) (string, error) {
	if envPass := os.Getenv("FOB_BACKUP_PASS"); envPass != "" {
		return envPass, nil
	}

	title := "🔒 Enter backup password"
	if creating {
		title = "🔒 Create backup password"
	}

	return promptPassword(
		title,
		"🔒 Confirm backup password",
		"FOB_BACKUP_PASS",
		"backup password",
		creating,
	)
}

// ErrNoTTY indicates a password prompt was required without a controlling terminal.
var ErrNoTTY = errors.New("no controlling terminal")

func promptPassword(title, confirmTitle, hint, subject string, confirm bool) (string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", fmt.Errorf(
			"%w: cannot prompt for a %s without a controlling terminal. Run interactively or use %s",
			ErrNoTTY,
			subject,
			hint,
		)
	}

	var password string

	fields := []huh.Field{
		huh.NewInput().
			Title(title).
			Prompt("Password: ").
			Value(&password).
			EchoMode(huh.EchoModePassword).
			Validate(func(str string) error {
				if str == "" {
					return errors.New("password cannot be empty")
				}

				return nil
			}),
	}

	var confirmPass string
	if confirm {
		fields = append(fields, huh.NewInput().
			Title(confirmTitle).
			Prompt("Confirm: ").
			Value(&confirmPass).
			EchoMode(huh.EchoModePassword).
			Validate(func(str string) error {
				if str != password {
					return errors.New("passwords do not match")
				}

				return nil
			}),
		)
	}

	form := huh.NewForm(huh.NewGroup(fields...))
	if err := form.Run(); err != nil {
		if pathErr, ok := errors.AsType[*os.PathError](err); ok && pathErr.Path == "/dev/tty" {
			return "", fmt.Errorf(
				"%w: cannot prompt for a %s without a controlling terminal. Run interactively or use %s",
				ErrNoTTY,
				subject,
				hint,
			)
		}

		return "", fmt.Errorf("failed to read password: %w", err)
	}

	return password, nil
}
