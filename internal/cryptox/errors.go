package cryptox

import "github.com/ayoisaiah/fob/internal/apperr"

var (
	errCiphertextTooShort = &apperr.Error{Message: "ciphertext too short"}
	errInvalidNonceLength = &apperr.Error{Message: "invalid nonce length"}
)
