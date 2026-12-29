package otpauth

import (
	"errors"

	"github.com/ayoisaiah/fob/internal/apperr"
)

var (
	ErrClipboardInit  = &apperr.Error{Message: "clipboard unavailable"}
	ErrClipboardEmpty = errors.New("clipboard is empty or does not contain a valid QR code/URI")
	ErrDecodeImage    = &apperr.Error{Message: "failed to decode image"}
	ErrImageTooLarge  = errors.New("image dimensions exceed maximum supported size")
	ErrNoQRFound      = &apperr.Error{Message: "no readable QR code found in image"}
	ErrInvalidURI     = errors.New("invalid URI")
	ErrInvalidScheme  = errors.New("invalid scheme: must be otpauth://")
	ErrMigrationURI   = errors.New(
		"Google Authenticator migration QR code detected; use 'fob import' instead",
	)
	ErrMissingSecret   = errors.New("missing secret in QR code")
	ErrMissingCounter  = errors.New("missing counter for HOTP account")
	ErrParseInt        = errors.New("failed to parse integer parameter")
	ErrUnsupportedType = errors.New("unsupported OTP type (supported: totp, hotp, steam, yandex)")
)
