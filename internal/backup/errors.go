package backup

import "github.com/ayoisaiah/fob/internal/apperr"

var (
	// Shared backup errors.
	errBackupPasswordEmpty = &apperr.Error{Message: "backup password cannot be empty"}
	errNoOTPAccounts       = &apperr.Error{Message: "no OTP accounts found in backup"}
	errNoPlaintextAccounts = &apperr.Error{Message: "no OTP accounts found in plaintext backup"}
	errNoValidAccounts     = &apperr.Error{Message: "no valid OTP accounts found in backup"}
	errUnsupportedType     = &apperr.Error{Message: unsupportedOTPType}
	errCounterOutOfRange   = &apperr.Error{Message: "counter out of range"}
	errInvalidYandexKeyLen = &apperr.Error{Message: "invalid Yandex key length"}
	errInvalidYandexPINLen = &apperr.Error{Message: "invalid Yandex PIN length"}
	errCannotPreserveOpts  = &apperr.Error{Message: "cannot preserve custom OTP settings"}
	errInvalidJSONBackup   = &apperr.Error{Message: "invalid JSON backup"}
	errUnrecognizedJSON    = &apperr.Error{Message: "unrecognized JSON backup format"}
	errFormatRequired      = &apperr.Error{Message: "backup format is required (one of: %s)"}
	errUnsupportedFormat   = &apperr.Error{Message: "unsupported backup format %q (supported: %s)"}
	errUnsupportedExport   = &apperr.Error{Message: "unsupported export format %q"}
	errEncryptUnsupported  = &apperr.Error{Message: "encryption is not supported for %s format"}
	errExportEntryIdx      = &apperr.Error{Message: "%s export entry %d (%s)"}
	errExportEntryLabel    = &apperr.Error{
		Message: "%s export %q (%s): %v (pass queries to 'fob export' to select specific accounts)",
	}
	errAllSkipped = &apperr.Error{Message: "%s"}

	// Aegis errors.
	errInvalidAegisJSON      = &apperr.Error{Message: "invalid Aegis JSON backup"}
	errInvalidEncAegisJSON   = &apperr.Error{Message: "invalid encrypted Aegis JSON backup"}
	errEncAegisUnsupported   = &apperr.Error{Message: "encrypted Aegis backups are not supported"}
	errAegisScryptLimits     = &apperr.Error{Message: "Aegis backup exceeds scrypt resource limits"}
	errAegisNoPasswordSlot   = &apperr.Error{Message: "encrypted Aegis backup has no password slot"}
	errAegisInvalidGCMParams = &apperr.Error{Message: "invalid Aegis GCM parameters"}
	errAegisDecryptFailed    = &apperr.Error{
		Message: "failed to decrypt Aegis backup: invalid password or corrupted data",
	}
	errAegisGenMasterKey     = &apperr.Error{Message: "generate Aegis master key"}
	errAegisGenSalt          = &apperr.Error{Message: "generate Aegis salt"}
	errAegisDeriveKey        = &apperr.Error{Message: "derive Aegis key"}
	errAegisEncryptMasterKey = &apperr.Error{Message: "encrypt Aegis master key"}
	errAegisEncryptDB        = &apperr.Error{Message: "encrypt Aegis database"}

	// andOTP errors.
	errInvalidAndOTPJSON   = &apperr.Error{Message: "invalid andOTP JSON backup"}
	errInvalidEncAndOTP    = &apperr.Error{Message: "invalid encrypted andOTP backup"}
	errEncAndOTPUnsupport  = &apperr.Error{Message: "encrypted andOTP backups are not supported"}
	errAndOTPPBKDF2Limit   = &apperr.Error{Message: "andOTP backup exceeds PBKDF2 iteration limit"}
	errAndOTPDecryptFailed = &apperr.Error{
		Message: "failed to decrypt andOTP backup: invalid password or corrupted data",
	}
	errAndOTPDeriveKey = &apperr.Error{Message: "derive andOTP key"}
	errAndOTPGenSalt   = &apperr.Error{Message: "generate andOTP salt"}
	errAndOTPEncrypt   = &apperr.Error{Message: "encrypt andOTP backup"}

	// Bitwarden errors.
	errInvalidBitwardenJSON = &apperr.Error{Message: "invalid Bitwarden JSON backup"}
	errEncBitwardenUnsup    = &apperr.Error{
		Message: "encrypted Bitwarden backups are not supported",
	}

	// Ente Auth errors.
	errInvalidEnteJSON    = &apperr.Error{Message: "invalid Ente Auth JSON backup"}
	errInvalidEncEnteJSON = &apperr.Error{Message: "invalid encrypted Ente Auth JSON backup"}
	errEncEnteUnsup       = &apperr.Error{Message: "encrypted Ente Auth backups are not supported"}
	errEnteArgon2Limits   = &apperr.Error{
		Message: "Ente Auth backup exceeds Argon2id resource limits",
	}
	errEnteInitXChaCha   = &apperr.Error{Message: "initialize XChaCha20-Poly1305"}
	errEnteDecryptFailed = &apperr.Error{
		Message: "failed to decrypt Ente Auth backup: invalid password or corrupted data",
	}
	errEnteGenSalt  = &apperr.Error{Message: "generate Ente Auth salt"}
	errEnteGenNonce = &apperr.Error{Message: "generate Ente Auth nonce"}

	// Fob JSON errors.
	errInvalidFobJSON  = &apperr.Error{Message: "invalid fob JSON backup"}
	errEncFobJSONUnsup = &apperr.Error{Message: "unsupported encrypted fob JSON backup"}

	// FreeOTP+ errors.
	errInvalidFreeOTPJSON = &apperr.Error{Message: "invalid FreeOTP+ JSON backup"}
	errFreeOTPEncodeSec   = &apperr.Error{Message: "entry %d: encode FreeOTP+ secret"}

	// Google Authenticator errors.
	errInvalidMigrationURI = &apperr.Error{
		Message: "invalid Google Authenticator migration URI",
	}
	errInvalidMigrationPayload = &apperr.Error{
		Message: "invalid Google Authenticator migration payload",
	}
	errInconsistentMigration = &apperr.Error{
		Message: "inconsistent or duplicate Google migration batch",
	}
	errIncompleteMigration = &apperr.Error{
		Message: "incomplete Google migration batch: received %d of %d parts",
	}
	errGoogleAccount         = &apperr.Error{Message: "account %q"}
	errGoogleUnsupportedAlgo = &apperr.Error{Message: "account %q: unsupported algorithm %q"}
	errGoogleDigits          = &apperr.Error{
		Message: "Google Authenticator migration only supports 6 or 8 digits (account %q has %d)",
	}
	errGooglePeriod = &apperr.Error{
		Message: "Google Authenticator migration only supports a 30-second period (account %q has %d)",
	}

	// KeePassXC errors.
	errInvalidKeePassXCCSV  = &apperr.Error{Message: "invalid KeePassXC CSV backup"}
	errKeePassXCMissingTOTP = &apperr.Error{Message: "KeePassXC CSV backup is missing TOTP column"}
	errKeePassXCRow         = &apperr.Error{Message: "row %d: invalid KeePassXC CSV backup"}
	errInvalidKeePassXCXML  = &apperr.Error{Message: "invalid KeePassXC XML backup"}
	errUnsupportedHexSec    = &apperr.Error{Message: "unsupported hex secret encoding"}
	errUnsupportedB64Sec    = &apperr.Error{Message: "unsupported Base64 secret encoding"}
	errInvalidOTPLength     = &apperr.Error{Message: "invalid TimeOtp-Length"}
	errInvalidOTPPeriod     = &apperr.Error{Message: "invalid TimeOtp-Period"}
	errKeePassXCWriteHeader = &apperr.Error{Message: "write KeePassXC CSV header"}
	errKeePassXCWriteRow    = &apperr.Error{Message: "write KeePassXC CSV row"}
	errKeePassXCFlush       = &apperr.Error{Message: "flush KeePassXC CSV"}

	// otpauth URI list errors.
	errBackupLine = &apperr.Error{Message: "line %d"}

	// Stratum errors.
	errInvalidStratumJSON = &apperr.Error{Message: "invalid Authenticator Pro JSON backup"}
	errEncStratumUnsup    = &apperr.Error{
		Message: "encrypted Authenticator Pro backups are not supported",
	}
	errInvalidEncStratum    = &apperr.Error{Message: "invalid encrypted Authenticator Pro backup"}
	errStratumDecryptFailed = &apperr.Error{
		Message: "failed to decrypt Authenticator Pro backup: invalid password or corrupted data",
	}
	errStratumGenSalt   = &apperr.Error{Message: "generate Authenticator Pro salt"}
	errStratumDeriveKey = &apperr.Error{Message: "derive Authenticator Pro key"}
	errStratumEncrypt   = &apperr.Error{Message: "encrypt Authenticator Pro backup"}

	// 2FAS errors.
	errInvalid2FASJSON   = &apperr.Error{Message: "invalid 2FAS JSON backup"}
	errEnc2FASUnsup      = &apperr.Error{Message: "encrypted 2FAS backups are not supported"}
	errTwoFASSteamDigits = &apperr.Error{Message: "%s uses %d Steam characters"}
)
