//go:build !windows

package app

import "github.com/ayoisaiah/fob/internal/apperr"

var errPassFilePermsUnix = &apperr.Error{
	Message: "password file %q has insecure permissions %04o (must be 0600)",
}
