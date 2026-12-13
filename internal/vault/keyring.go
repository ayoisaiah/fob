package vault

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/charmbracelet/huh"
	"golang.org/x/crypto/argon2"
)

const (
	defaultArgonTime    uint32 = 3
	defaultArgonMemory  uint32 = 64 * 1024 // 64 MiB
	defaultArgonThreads uint8  = 4
	defaultKeyLen       uint32 = 32 // AES-256
	defaultSaltLen             = 16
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

func generateSalt() ([]byte, error) {
	salt := make([]byte, defaultSaltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("failed to generate salt: %w", err)
	}

	return salt, nil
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

func deriveLegacySHA256Key(password string) []byte {
	hash := sha256.Sum256([]byte(password))
	return hash[:]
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

	var password string

	title := "🔒 Enter vault password"
	if creating {
		title = "🔒 Create vault password"
	}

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

	var confirm string
	if creating {
		fields = append(fields, huh.NewInput().
			Title("🔒 Confirm vault password").
			Prompt("Confirm: ").
			Value(&confirm).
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
		var pathErr *os.PathError
		if errors.As(err, &pathErr) && pathErr.Path == "/dev/tty" {
			return "", errors.New(
				"cannot prompt for a vault password without a controlling terminal. Run interactively or set FOB_PASS",
			)
		}

		return "", fmt.Errorf("failed to read password: %w", err)
	}

	return password, nil
}
