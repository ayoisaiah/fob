package vault

import "errors"

// ErrKeychainUnavailable indicates the OS keychain cannot be reached.
var ErrKeychainUnavailable = errors.New("os keychain is unavailable")

// ErrKeychainDisabled means this keychain has no credential for the vault.
var ErrKeychainDisabled = errors.New("keychain unlock is disabled")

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
