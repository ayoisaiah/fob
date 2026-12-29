package backup

import "errors"

var (
	// Shared backup errors.
	errBackupPasswordEmpty = errors.New("backup password cannot be empty")
	errNoOTPAccounts       = errors.New("no OTP accounts found in backup")
	errNoPlaintextAccounts = errors.New("no OTP accounts found in plaintext backup")
	errNoValidAccounts     = errors.New("no valid OTP accounts found in backup")
	errUnsupportedType     = errors.New(unsupportedOTPType)
	errCounterOutOfRange   = errors.New("counter out of range")
	errInvalidYandexKeyLen = errors.New("invalid Yandex key length")
	errInvalidYandexPINLen = errors.New("invalid Yandex PIN length")
	errCannotPreserveOpts  = errors.New("cannot preserve custom OTP settings")
	errInvalidJSONBackup   = errors.New("invalid JSON backup")
	errUnrecognizedJSON    = errors.New("unrecognized JSON backup format")

	// Aegis errors.
	errInvalidAegisJSON      = errors.New("invalid Aegis JSON backup")
	errInvalidEncAegisJSON   = errors.New("invalid encrypted Aegis JSON backup")
	errEncAegisUnsupported   = errors.New("encrypted Aegis backups are not supported")
	errAegisScryptLimits     = errors.New("Aegis backup exceeds scrypt resource limits")
	errAegisNoPasswordSlot   = errors.New("encrypted Aegis backup has no password slot")
	errAegisInvalidGCMParams = errors.New("invalid Aegis GCM parameters")
	errAegisDecryptFailed    = errors.New(
		"failed to decrypt Aegis backup: invalid password or corrupted data",
	)

	// andOTP errors.
	errInvalidAndOTPJSON   = errors.New("invalid andOTP JSON backup")
	errInvalidEncAndOTP    = errors.New("invalid encrypted andOTP backup")
	errEncAndOTPUnsupport  = errors.New("encrypted andOTP backups are not supported")
	errAndOTPPBKDF2Limit   = errors.New("andOTP backup exceeds PBKDF2 iteration limit")
	errAndOTPDecryptFailed = errors.New(
		"failed to decrypt andOTP backup: invalid password or corrupted data",
	)

	// Bitwarden errors.
	errInvalidBitwardenJSON = errors.New("invalid Bitwarden JSON backup")
	errEncBitwardenUnsup    = errors.New("encrypted Bitwarden backups are not supported")

	// Ente Auth errors.
	errInvalidEnteJSON    = errors.New("invalid Ente Auth JSON backup")
	errInvalidEncEnteJSON = errors.New("invalid encrypted Ente Auth JSON backup")
	errEncEnteUnsup       = errors.New("encrypted Ente Auth backups are not supported")
	errEnteArgon2Limits   = errors.New("Ente Auth backup exceeds Argon2id resource limits")
	errEnteDecryptFailed  = errors.New(
		"failed to decrypt Ente Auth backup: invalid password or corrupted data",
	)

	// Fob JSON errors.
	errInvalidFobJSON  = errors.New("invalid fob JSON backup")
	errEncFobJSONUnsup = errors.New("unsupported encrypted fob JSON backup")

	// FreeOTP+ errors.
	errInvalidFreeOTPJSON = errors.New("invalid FreeOTP+ JSON backup")

	// Google Authenticator errors.
	errInvalidMigrationURI     = errors.New("invalid Google Authenticator migration URI")
	errInvalidMigrationPayload = errors.New("invalid Google Authenticator migration payload")
	errInconsistentMigration   = errors.New("inconsistent or duplicate Google migration batch")

	// KeePassXC errors.
	errInvalidKeePassXCCSV  = errors.New("invalid KeePassXC CSV backup")
	errKeePassXCMissingTOTP = errors.New("KeePassXC CSV backup is missing TOTP column")
	errInvalidKeePassXCXML  = errors.New("invalid KeePassXC XML backup")
	errUnsupportedHexSec    = errors.New("unsupported hex secret encoding")
	errUnsupportedB64Sec    = errors.New("unsupported Base64 secret encoding")
	errInvalidOTPLength     = errors.New("invalid TimeOtp-Length")
	errInvalidOTPPeriod     = errors.New("invalid TimeOtp-Period")

	// Stratum errors.
	errInvalidStratumJSON   = errors.New("invalid Authenticator Pro JSON backup")
	errEncStratumUnsup      = errors.New("encrypted Authenticator Pro backups are not supported")
	errInvalidEncStratum    = errors.New("invalid encrypted Authenticator Pro backup")
	errStratumDecryptFailed = errors.New(
		"failed to decrypt Authenticator Pro backup: invalid password or corrupted data",
	)

	// 2FAS errors.
	errInvalid2FASJSON = errors.New("invalid 2FAS JSON backup")
	errEnc2FASUnsup    = errors.New("encrypted 2FAS backups are not supported")
)
