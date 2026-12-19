package account

import (
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"fmt"
	"hash"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ayoisaiah/fob/internal/otp"
)

const (
	MaxIssuerLength  = 32
	MaxAccountLength = 64
	DefaultDigits    = 6
	DefaultPeriod    = 30
)

var errUnsupportedAlgorithm = errors.New("unsupported hashing algorithm")

// Algorithm is a type-safe wrapper for TOTP hashing algorithms.
type Algorithm string

const (
	AlgoSHA1   Algorithm = "SHA1"
	AlgoSHA256 Algorithm = "SHA256"
	AlgoSHA512 Algorithm = "SHA512"
)

// ParseAlgorithm normalizes input strings (e.g. "sha256" -> AlgoSHA256).
func ParseAlgorithm(s string) (Algorithm, error) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "", "SHA1", "SHA-1":
		return AlgoSHA1, nil
	case "SHA256", "SHA-256":
		return AlgoSHA256, nil
	case "SHA512", "SHA-512":
		return AlgoSHA512, nil
	default:
		return AlgoSHA1, errUnsupportedAlgorithm
	}
}

// HashFunc returns the hash constructor for the algorithm.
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

// Entry represents a single TOTP authenticator account.
type Entry struct {
	CreatedAt time.Time `json:"created_at,omitzero"`
	Issuer    string    `json:"issuer"`
	Account   string    `json:"account,omitempty"`
	Secret    string    `json:"secret"`
	Algorithm Algorithm `json:"algorithm"`
	Digits    int       `json:"digits"`
	Period    int       `json:"period"`
	PinOrder  int       `json:"pin_order,omitempty"`
}

// Label returns the formatted identifier (issuer or issuer:account).
//
//nolint:gocritic // Value receiver lets callers invoke Label() on non-addressable map/return values.
func (e Entry) Label() string {
	if e.Account == "" {
		return e.Issuer
	}

	return e.Issuer + ":" + e.Account
}

// IsPinned reports whether the entry is pinned.
//
//nolint:gocritic // Value receiver lets callers invoke IsPinned() on non-addressable map/return values.
func (e Entry) IsPinned() bool {
	return e.PinOrder > 0
}

// ValidateLabelLength counts Unicode characters, not UTF-8 bytes.
func ValidateLabelLength(issuer, account string) error {
	if utf8.RuneCountInString(issuer) > MaxIssuerLength {
		return fmt.Errorf("issuer cannot exceed %d characters", MaxIssuerLength)
	}

	if utf8.RuneCountInString(account) > MaxAccountLength {
		return fmt.Errorf("account cannot exceed %d characters", MaxAccountLength)
	}

	return nil
}

// Normalize trims labels, fills default algorithm/digits/period when empty,
// normalizes the Base32 secret, and validates every field.
func (e *Entry) Normalize() error {
	e.Issuer = strings.TrimSpace(e.Issuer)
	e.Account = strings.TrimSpace(e.Account)

	if e.Issuer == "" {
		return errors.New("issuer cannot be empty")
	}

	if err := ValidateLabelLength(e.Issuer, e.Account); err != nil {
		return err
	}

	if strings.IndexFunc(e.Label(), unicode.IsControl) >= 0 {
		return errors.New("invalid label")
	}

	algo, err := ParseAlgorithm(string(e.Algorithm))
	if err != nil {
		return err
	}

	e.Algorithm = algo

	if e.Digits == 0 {
		e.Digits = DefaultDigits
	}

	if e.Period == 0 {
		e.Period = DefaultPeriod
	}

	if err := otp.ValidateParams(e.Secret, e.Period, e.Digits); err != nil {
		return err
	}

	e.Secret = otp.NormalizeSecret(e.Secret)

	return nil
}
