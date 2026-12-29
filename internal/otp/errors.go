package otp

import "errors"

var (
	ErrEmptySecret   = errors.New("secret cannot be empty")
	ErrInvalidSecret = errors.New("invalid base32 secret")
	ErrInvalidPIN    = errors.New("PIN cannot be empty")
	ErrInvalidPeriod = errors.New("period must be greater than 0")
	ErrInvalidDigits = errors.New("invalid digits count")
	ErrInvalidTime   = errors.New("timestamp must not be negative")
)
