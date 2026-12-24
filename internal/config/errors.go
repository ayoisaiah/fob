package config

import "github.com/ayoisaiah/fob/internal/apperr"

var (
	errResolvePath         = &apperr.Error{Message: "could not resolve path"}
	errCreateConfigDir     = &apperr.Error{Message: "failed to create config directory"}
	errCheckConfigDir      = &apperr.Error{Message: "failed to check config directory"}
	errWriteConfig         = &apperr.Error{Message: "writing default config failed"}
	errReadConfig          = &apperr.Error{Message: "reading config file failed"}
	errInvalidDefaultVault = &apperr.Error{Message: "invalid config default_vault"}
	errInvalidTheme        = &apperr.Error{
		Message: "invalid config theme %q: must be one of %s, %s, or %s",
	}
	errInvalidDuration = &apperr.Error{
		Message: "%s must be a duration such as %s or 0 to disable",
	}
	errInvalidDefaultDigits = &apperr.Error{
		Message: "invalid config defaults.digits (%d): must be between 6 and 8",
	}
	errInvalidDefaultPeriod = &apperr.Error{
		Message: "invalid config defaults.period (%d): must be greater than 0",
	}
	errInvalidDefaultAlgo = &apperr.Error{Message: "invalid config defaults.algorithm"}
	errInvalidVaultName   = &apperr.Error{
		Message: "vault names must start with a letter or digit and contain up to 64 ASCII letters, digits, underscores or hyphens",
	}
)
