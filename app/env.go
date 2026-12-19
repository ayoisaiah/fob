package app

import "strings"

// envWithoutSecrets returns env without fob's password environment variables.
func envWithoutSecrets(env []string) []string {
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
