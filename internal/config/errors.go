package config

import "errors"

var errInvalidVaultName = errors.New(
	"vault names must start with a letter or digit and contain up to 64 ASCII letters, digits, underscores or hyphens",
)
