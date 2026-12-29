package vaultfile

import (
	"errors"

	"github.com/ayoisaiah/fob/internal/apperr"
)

var (
	ErrCorruptVault = &apperr.Error{Message: "corrupt vault file"}
	ErrUnlockFailed = &apperr.Error{
		Message: "failed to decrypt vault (wrong password or tampered file)",
	}
	ErrNotFobVault = &apperr.Error{Message: "not a fob vault"}

	errBackupPasswordEmpty    = errors.New("backup password cannot be empty")
	errBackupPasswordRequired = errors.New("encrypted fob backup requires a password")
	errBackupEmpty            = errors.New("no OTP accounts found in encrypted backup")
	errDuplicateAccountLabel  = errors.New("duplicate account label")

	errInvalidKDFTime         = errors.New("invalid kdf time parameter")
	errInvalidKDFMemory       = errors.New("invalid kdf memory parameter")
	errInvalidKDFThreads      = errors.New("invalid kdf threads parameter")
	errBackupKDFExceedsLimit  = errors.New("encrypted backup kdf parameters exceed safe limit")
	errTruncatedHeader        = errors.New("truncated header")
	errInvalidSlotCount       = errors.New("invalid slot count")
	errMultiplePasswordSlots  = errors.New("multiple password slots")
	errDuplicateSlotID        = errors.New("duplicate slot id")
	errExpectedOnePasswordSlt = errors.New("expected exactly one password slot")
	errCiphertextTooShort     = errors.New("ciphertext too short")
	errTruncatedSlot          = errors.New("truncated slot")
	errTruncatedKDFParams     = errors.New("truncated kdf params")
	errInvalidSalt            = errors.New("invalid salt")
	errTruncatedWrappedKey    = errors.New("truncated wrapped key")
	errInvalidSlotNonce       = errors.New("invalid slot nonce")
)
