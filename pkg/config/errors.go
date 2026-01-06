package config

import (
	"github.com/ayoisaiah/fob/internal/apperr"
)

var (
	errResolvePath = &apperr.Error{
		Message: "could not resolve path",
	}

	errCreateConfigDir = &apperr.Error{
		Message: "failed to create config directory",
	}

	errCheckConfigDir = &apperr.Error{
		Message: "failed to check config directory",
	}

	errInsecurePermissions = &apperr.Error{
		Message: "insecure directory permissions (must be 0700)",
	}

	errWriteConfig = &apperr.Error{
		Message: "writing default config failed",
	}

	errReadConfig = &apperr.Error{
		Message: "reading config file failed",
	}

	errConfigOption = &apperr.Error{
		Message: "config option error",
	}

	errServiceNameRequired = &apperr.Error{
		Message: "service name is required",
	}
)
