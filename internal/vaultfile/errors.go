package vaultfile

import "github.com/ayoisaiah/fob/internal/apperr"

var (
	ErrCorruptVault = &apperr.Error{Message: "corrupt vault file"}
	ErrUnlockFailed = &apperr.Error{
		Message: "failed to decrypt vault (wrong password or tampered file)",
	}
	ErrNotFobVault = &apperr.Error{Message: "not a fob vault"}

	errBackupPasswordEmpty    = &apperr.Error{Message: "backup password cannot be empty"}
	errBackupPasswordRequired = &apperr.Error{Message: "encrypted fob backup requires a password"}
	errBackupEmpty            = &apperr.Error{Message: "no OTP accounts found in encrypted backup"}
	errOTPEntry               = &apperr.Error{Message: "OTP entry %d"}
	errDuplicateAccountLabel  = &apperr.Error{Message: "duplicate account label"}
	errJSONMarshal            = &apperr.Error{Message: "json marshal error"}
	errGenerateRandom         = &apperr.Error{Message: "failed to generate %s"}

	errInvalidKDFTime        = &apperr.Error{Message: "invalid kdf time parameter"}
	errInvalidKDFMemory      = &apperr.Error{Message: "invalid kdf memory parameter"}
	errInvalidKDFThreads     = &apperr.Error{Message: "invalid kdf threads parameter"}
	errBackupKDFExceedsLimit = &apperr.Error{
		Message: "encrypted backup kdf parameters exceed safe limit",
	}
	errTruncatedHeader        = &apperr.Error{Message: "truncated header"}
	errInvalidSlotCount       = &apperr.Error{Message: "invalid slot count"}
	errMultiplePasswordSlots  = &apperr.Error{Message: "multiple password slots"}
	errDuplicateSlotID        = &apperr.Error{Message: "duplicate slot id"}
	errExpectedOnePasswordSlt = &apperr.Error{Message: "expected exactly one password slot"}
	errCiphertextTooShort     = &apperr.Error{Message: "ciphertext too short"}
	errTruncatedSlot          = &apperr.Error{Message: "truncated slot"}
	errTruncatedKDFParams     = &apperr.Error{Message: "truncated kdf params"}
	errUnsupportedKDF         = &apperr.Error{Message: "unsupported kdf %d"}
	errInvalidSalt            = &apperr.Error{Message: "invalid salt"}
	errUnsupportedSlotType    = &apperr.Error{Message: "unsupported slot type %d"}
	errTruncatedWrappedKey    = &apperr.Error{Message: "truncated wrapped key"}
	errInvalidSlotNonce       = &apperr.Error{Message: "invalid slot nonce"}
)
