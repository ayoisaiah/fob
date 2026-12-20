package app

import "github.com/ayoisaiah/fob/internal/vault"

// envWithoutSecrets returns env without fob's password environment variables.
func envWithoutSecrets(env []string) []string {
	return vault.EnvWithoutSecrets(env)
}
