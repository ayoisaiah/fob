//go:build darwin || linux

package vault

import "github.com/ayoisaiah/fob/internal/apperr"

var errInvalidKeychainFmt = &apperr.Error{Message: "invalid key format in keychain"}
