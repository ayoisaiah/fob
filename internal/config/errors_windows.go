//go:build windows

package config

import "github.com/ayoisaiah/fob/internal/apperr"

var (
	errMissingAbsDataDir  = &apperr.Error{Message: "missing absolute data directory"}
	errExpectedPrivateDir = &apperr.Error{Message: "expected a private vault directory at %q"}
	errCheckVaultDir      = &apperr.Error{Message: "check vault directory %q"}
)
