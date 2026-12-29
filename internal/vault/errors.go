package vault

import (
	"errors"
	"fmt"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/vaultfile"
)

var (
	// Exported errors.
	ErrItemNotFound = &apperr.Error{Message: "authenticator not found in vault"}
	ErrImportStrict = &apperr.Error{
		Message: "strict import aborted because entries would be left out or renamed",
	}
	ErrVaultChanged = &apperr.Error{
		Message: "vault changed on disk by another process; close and reopen fob (or re-run the command) and retry",
	}
	ErrVaultBusy    = &apperr.Error{Message: "vault is busy"}
	ErrCorruptVault = vaultfile.ErrCorruptVault
	ErrUnlockFailed = vaultfile.ErrUnlockFailed
	ErrNotFobVault  = vaultfile.ErrNotFobVault

	// ErrKeychainUnavailable indicates the OS keychain cannot be reached.
	ErrKeychainUnavailable = &apperr.Error{Message: "os keychain is unavailable"}
	// ErrKeychainTimeout indicates the OS keychain did not respond in time.
	ErrKeychainTimeout = &apperr.Error{Message: "timed out waiting for os keychain"}
	// ErrKeychainDisabled means this keychain has no credential for the vault.
	ErrKeychainDisabled = &apperr.Error{Message: "keychain unlock is disabled"}

	// Internal vault operation errors.
	errDEKNotInitialized = errors.New("vault encryption key is not initialized")
	errEmptyPassword     = errors.New("password cannot be empty")
	errUnlockWithPass    = errors.New("unlock with the current password before changing it")

	// Keychain and slot errors.
	errKeychainCredMismatch  = errors.New("stored keychain credential did not match")
	errUnlockMethodLimit     = errors.New("vault has reached its limit for unlock methods")
	errDisableKeychainUnlock = errors.New(
		"unlock with the current password before disabling keychain unlock",
	)
	errInvalidKeychainLen = errors.New("invalid key length in keychain")
)

func labelErr(label string) error {
	return errors.New(label)
}

func errDuplicateSecret(label string) error {
	return fmt.Errorf("an authenticator with this secret key already exists: %s", label)
}

func errDuplicateAuth(label string) error {
	return fmt.Errorf("authenticator '%s' already exists; use --force to overwrite", label)
}
