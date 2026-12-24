package account

import "github.com/ayoisaiah/fob/internal/apperr"

var (
	errUnsupportedAlgorithm = &apperr.Error{Message: "unsupported hashing algorithm"}
	errUnsupportedType      = &apperr.Error{Message: "unsupported OTP type"}
	errIssuerTooLong        = &apperr.Error{Message: "issuer cannot exceed %d characters"}
	errAccountTooLong       = &apperr.Error{Message: "account cannot exceed %d characters"}
	errEmptyIssuer          = &apperr.Error{Message: "issuer cannot be empty"}
	errInvalidLabel         = &apperr.Error{Message: "invalid label"}
	errDigitsRange          = &apperr.Error{Message: "must be between %d and %d"}
)
