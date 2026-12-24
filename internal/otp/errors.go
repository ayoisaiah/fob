package otp

import "github.com/ayoisaiah/fob/internal/apperr"

var (
	ErrEmptySecret   = &apperr.Error{Message: "secret cannot be empty"}
	ErrInvalidSecret = &apperr.Error{Message: "invalid base32 secret"}
	ErrInvalidPIN    = &apperr.Error{Message: "PIN cannot be empty"}
	ErrInvalidPeriod = &apperr.Error{Message: "period must be greater than 0"}
	ErrInvalidDigits = &apperr.Error{Message: "invalid digits count"}
	ErrInvalidTime   = &apperr.Error{Message: "timestamp must not be negative"}
)
