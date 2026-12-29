package cryptox

import "errors"

var (
	errCiphertextTooShort = errors.New("ciphertext too short")
	errInvalidNonceLength = errors.New("invalid nonce length")
)
