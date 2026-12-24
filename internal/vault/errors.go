package vault

import (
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
	errDuplicateSecretTpl = &apperr.Error{
		Message: "an authenticator with this secret key already exists: %s",
	}
	errDuplicateAuthTpl = &apperr.Error{
		Message: "authenticator '%s' already exists; use --force to overwrite",
	}
	errDuplicateBatchRemove = &apperr.Error{
		Message: "duplicate authenticator in batch removal: %s",
	}
	errAuthAlreadyExists = &apperr.Error{Message: "authenticator '%s' already exists"}
	errNotHOTPEntry      = &apperr.Error{Message: "authenticator '%s' is not an HOTP entry"}
	errDEKNotInitialized = &apperr.Error{Message: "vault encryption key is not initialized"}
	errEmptyPassword     = &apperr.Error{Message: "password cannot be empty"}
	errUnlockWithPass    = &apperr.Error{
		Message: "unlock with the current password before changing it",
	}
	errKeychainUnreachable = &apperr.Error{Message: "could not reach keychain"}
	errKeychainUpdate      = &apperr.Error{Message: "could not update keychain"}

	// Keychain and slot errors.
	errCheckKeychainCred    = &apperr.Error{Message: "checking keychain credential"}
	errStoreKeychainKey     = &apperr.Error{Message: "failed to store vault key in keychain"}
	errVerifyKeychainKey    = &apperr.Error{Message: "failed to verify vault key in keychain"}
	errKeychainCredMismatch = &apperr.Error{Message: "stored keychain credential did not match"}
	errUnlockMethodLimit    = &apperr.Error{
		Message: "vault has reached its limit for unlock methods",
	}
	errDisableKeychainUnlock = &apperr.Error{
		Message: "unlock with the current password before disabling keychain unlock",
	}
	errKeychainCleanup = &apperr.Error{
		Message: "keychain cleanup failed (remove %s manually)",
	}
	errInvalidKeychainLen = &apperr.Error{Message: "invalid key length in keychain"}

	// Storage errors.
	errCreateDir      = &apperr.Error{Message: "failed to create directory"}
	errCreateTempFile = &apperr.Error{Message: "failed to create temp file"}
	errWriteData      = &apperr.Error{Message: "failed to write data"}
	errSyncData       = &apperr.Error{Message: "failed to sync data"}
	errCloseTempFile  = &apperr.Error{Message: "failed to close temp file"}
	errRenameFile     = &apperr.Error{Message: "failed to rename file"}
	errCheckVaultRev  = &apperr.Error{Message: "failed to check vault revision"}
	errJSONMarshal    = &apperr.Error{Message: "json marshal error"}
	errEncryption     = &apperr.Error{Message: "encryption error"}
	errReadVaultFile  = &apperr.Error{Message: "failed to read vault file"}

	// Lock errors.
	errOpenLockFile = &apperr.Error{
		Message: "failed to open vault lock file %s (check permissions on the vault directory)",
	}
	errLockVaultFile = &apperr.Error{Message: "failed to lock vault file %s"}
	errVaultBusyPath = &apperr.Error{
		Message: "wait for other fob processes to finish and retry",
	}
	errLabel = &apperr.Error{Message: "%s"}
)

func labelErr(label string) error {
	return errLabel.Fmt(label)
}

func errDuplicateSecret(label string) error {
	return errDuplicateSecretTpl.Fmt(label)
}

func errDuplicateAuth(label string) error {
	return errDuplicateAuthTpl.Fmt(label)
}
