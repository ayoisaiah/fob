package vault

import (
	"sync/atomic"
)

var keychainQuiet atomic.Bool

// SetKeychainQuiet suppresses the slow-keychain stderr notice (e.g., inside the TUI).
func SetKeychainQuiet(quiet bool) {
	keychainQuiet.Store(quiet)
}

// Keychain stores and retrieves 32-byte slot keys in the OS keychain.
type Keychain interface {
	Set(account string, key []byte) error
	// Get returns os.ErrNotExist when this keychain has no matching credential.
	Get(account string) ([]byte, error)
	Delete(account string) error
}

// DefaultKeychain returns the platform OS keychain implementation.
//
//nolint:ireturn // Platform keychain implementation is selected by build tags.
func DefaultKeychain() Keychain {
	return osKeychain{}
}
