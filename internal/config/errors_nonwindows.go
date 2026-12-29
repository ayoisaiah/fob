//go:build !windows

package config

import "github.com/ayoisaiah/fob/internal/apperr"

var errNotDirectory = &apperr.Error{Message: "config path is not a directory: %s"}
