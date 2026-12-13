package config

import (
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"hash"
	"strings"

	"github.com/ayoisaiah/fob/internal/apperr"
)

var errUnsupportedAlgorithm = &apperr.Error{
	Message: "unsupported hashing algorithm",
}

// Algorithm is a type-safe wrapper for hashing algorithms.
type Algorithm string

const (
	AlgoSHA1   Algorithm = "SHA1"
	AlgoSHA256 Algorithm = "SHA256"
	AlgoSHA512 Algorithm = "SHA512"
)

// parseAlgorithm normalizes input strings (e.g. "sha256" -> AlgoSHA256).
func parseAlgorithm(s string) (Algorithm, error) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "", "SHA1", "SHA-1":
		return AlgoSHA1, nil
	case "SHA256", "SHA-256":
		return AlgoSHA256, nil
	case "SHA512", "SHA-512":
		return AlgoSHA512, nil
	default:
		return AlgoSHA1, errUnsupportedAlgorithm.WithCtx(s)
	}
}

// HashFunc returns the actual crypto function needed by the OTP package.
func (a Algorithm) HashFunc() func() hash.Hash {
	switch a {
	case AlgoSHA1:
		return sha1.New
	case AlgoSHA256:
		return sha256.New
	case AlgoSHA512:
		return sha512.New
	default:
		return sha1.New
	}
}
