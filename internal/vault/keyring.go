package vault

import (
	"os"
	"strings"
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

// Exists reports whether a vault file already exists at path.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
