package otpauth

import "github.com/ayoisaiah/fob/internal/apperr"

var (
	ErrClipboardInit  = &apperr.Error{Message: "clipboard unavailable"}
	ErrClipboardEmpty = &apperr.Error{
		Message: "clipboard is empty or does not contain a valid QR code/URI",
	}
	ErrDecodeImage   = &apperr.Error{Message: "failed to decode image"}
	ErrImageTooLarge = &apperr.Error{Message: "image dimensions exceed maximum supported size"}
	ErrScanImage     = &apperr.Error{Message: "failed to convert image for scanning"}
	ErrNoQRFound     = &apperr.Error{Message: "no readable QR code found in image"}
	ErrInvalidURI    = &apperr.Error{Message: "invalid URI"}
	ErrInvalidScheme = &apperr.Error{Message: "invalid scheme: must be otpauth://"}
	ErrMigrationURI  = &apperr.Error{
		Message: "Google Authenticator migration QR code detected; use 'fob import' instead",
	}
	ErrMissingSecret   = &apperr.Error{Message: "missing secret in QR code"}
	ErrMissingCounter  = &apperr.Error{Message: "missing counter for HOTP account"}
	ErrParseInt        = &apperr.Error{Message: "failed to parse integer parameter"}
	ErrUnsupportedType = &apperr.Error{
		Message: "unsupported OTP type (supported: totp, hotp, steam, yandex)",
	}

	errEncodeQR = &apperr.Error{Message: "encode QR code"}
)
