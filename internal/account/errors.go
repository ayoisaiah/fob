package account

import "errors"

var (
	errUnsupportedAlgorithm = errors.New("unsupported hashing algorithm")
	errUnsupportedType      = errors.New("unsupported OTP type")
	errEmptyIssuer          = errors.New("issuer cannot be empty")
	errInvalidLabel         = errors.New("invalid label")
)
