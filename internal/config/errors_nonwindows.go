//go:build !windows

package config

import "github.com/ayoisaiah/fob/internal/apperr"

var (
	errInsecurePermissions = &apperr.Error{
		Message: "insecure directory permissions (must be 0700): %s is %#o",
	}
	errNotDirectory = &apperr.Error{Message: "config path is not a directory: %s"}
)
