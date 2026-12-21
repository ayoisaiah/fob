package vault

import (
	"os"
	"strings"

	"github.com/ayoisaiah/fob/internal/vaultfile"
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
	defaultArgonTime    = vaultfile.DefaultArgonTime
	defaultArgonMemory  = vaultfile.DefaultArgonMemory
	defaultArgonThreads = vaultfile.DefaultArgonThreads
	defaultSaltLen      = vaultfile.DefaultSaltLen

	maxBackupArgonTime   = vaultfile.MaxBackupArgonTime
	maxBackupArgonMemory = vaultfile.MaxBackupArgonMemory
)

type argon2Params = vaultfile.Argon2Params

var (
	defaultArgon2Params  = vaultfile.DefaultArgon2Params
	validateArgon2Params = vaultfile.ValidateArgon2Params
	generateSalt         = vaultfile.GenerateSalt
	generateRandomBytes  = vaultfile.GenerateRandomBytes
	generateID           = vaultfile.GenerateID
	deriveArgon2idKey    = vaultfile.DeriveArgon2idKey
)

// Exists reports whether a vault file already exists at path.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
