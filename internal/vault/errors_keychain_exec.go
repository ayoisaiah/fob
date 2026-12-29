//go:build darwin || linux

package vault

import "errors"

var errInvalidKeychainFmt = errors.New("invalid key format in keychain")
