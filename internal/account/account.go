package account

import (
	"cmp"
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

var (
	errUnsupportedAlgorithm = errors.New("unsupported hashing algorithm")
	errUnsupportedType      = errors.New("unsupported OTP type")
)

// Type identifies the OTP algorithm family for an account entry.
type Type string

const (
	TypeTOTP   Type = "totp"
	TypeHOTP   Type = "hotp"
	TypeSteam  Type = "steam"
	TypeYandex Type = "yandex"
	TypeMOTP   Type = "motp"
)

// ParseType normalizes an OTP type string, defaulting empty values to TypeTOTP.
func ParseType(s string) (Type, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "totp":
		return TypeTOTP, nil
	case "hotp":
		return TypeHOTP, nil
	case "steam":
		return TypeSteam, nil
	case "yandex", "yaotp":
		return TypeYandex, nil
	case "motp":
		return TypeMOTP, nil
	default:
		return "", errUnsupportedType
	}
}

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

// Entry represents a single OTP authenticator account.
type Entry struct {
	CreatedAt time.Time `json:"created_at,omitzero"`
	Issuer    string    `json:"issuer"`
	Account   string    `json:"account,omitempty"`
	Secret    string    `json:"secret"`
	Type      Type      `json:"type,omitempty"`
	Algorithm Algorithm `json:"algorithm"`
	PIN       string    `json:"pin,omitempty"`
	Digits    int       `json:"digits"`
	Period    int       `json:"period,omitzero"`
	Counter   uint64    `json:"counter,omitzero"`
	PinOrder  int       `json:"pin_order,omitzero"`
}

// EffectiveType returns the entry's OTP type, defaulting empty values to TypeTOTP
// so existing vaults remain backwards compatible.
//
//nolint:gocritic // Value receiver matches Label() and IsPinned().
func (e Entry) EffectiveType() Type {
	if e.Type == "" {
		return TypeTOTP
	}

	return e.Type
}

// IsTimeBased reports whether the entry rotates on a time interval.
//
//nolint:gocritic // Value receiver matches Label() and IsPinned().
func (e Entry) IsTimeBased() bool {
	return e.EffectiveType() != TypeHOTP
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

// Normalize trims labels, fills default type/algorithm/digits/period when empty,
// normalizes the secret, and validates every field.
func (e *Entry) Normalize() error {
	e.Issuer = strings.TrimSpace(e.Issuer)
	e.Account = strings.TrimSpace(e.Account)
	e.PIN = strings.TrimSpace(e.PIN)

	if e.Issuer == "" {
		return errors.New("issuer cannot be empty")
	}

	if err := ValidateLabelLength(e.Issuer, e.Account); err != nil {
		return err
	}

	if strings.IndexFunc(e.Label(), unicode.IsControl) >= 0 {
		return errors.New("invalid label")
	}

	typ, err := ParseType(string(e.Type))
	if err != nil {
		return err
	}

	e.Type = typ

	return e.normalizeByType()
}

// ApplyDefaults fills missing OTP settings after the scheme is known.
func (e *Entry) ApplyDefaults() {
	switch e.EffectiveType() {
	case TypeSteam:
		e.Algorithm = AlgoSHA1
		e.Digits = cmp.Or(e.Digits, otp.SteamDigits)
		e.Period = cmp.Or(e.Period, otp.SteamPeriod)
	case TypeYandex:
		e.Algorithm = AlgoSHA256
		e.Digits = cmp.Or(e.Digits, otp.YandexDigits)
		e.Period = cmp.Or(e.Period, otp.YandexPeriod)
	case TypeMOTP:
		e.Algorithm = AlgoSHA1
		e.Digits = cmp.Or(e.Digits, otp.MOTPDigits)
		e.Period = cmp.Or(e.Period, otp.MOTPPeriod)
	case TypeTOTP, TypeHOTP:
		e.Algorithm = cmp.Or(e.Algorithm, AlgoSHA1)

		e.Digits = cmp.Or(e.Digits, DefaultDigits)
		if e.IsTimeBased() {
			e.Period = cmp.Or(e.Period, DefaultPeriod)
		} else {
			e.Period = 0
		}
	}
}

func (e *Entry) normalizeByType() error {
	e.ApplyDefaults()

	switch e.Type {
	case TypeHOTP, TypeTOTP:
		algo, err := ParseAlgorithm(string(e.Algorithm))
		if err != nil {
			return err
		}

		e.Algorithm = algo
		if e.Type == TypeHOTP {
			err = otp.ValidateHOTPParams(e.Secret, e.Digits)
		} else {
			err = otp.ValidateParams(e.Secret, e.Period, e.Digits)
		}

		if err != nil {
			return err
		}
	case TypeSteam, TypeYandex:
		return e.normalizeFixedScheme()
	case TypeMOTP:
		if err := otp.ValidateMOTPParams(e.Secret, e.PIN, e.Period, e.Digits); err != nil {
			return err
		}

		e.Secret = otp.NormalizeHexSecret(e.Secret)

		return nil
	}

	e.Secret = otp.NormalizeSecret(e.Secret)

	return nil
}

func (e *Entry) normalizeFixedScheme() error {
	if _, err := otp.DecodeSecret(e.Secret); err != nil {
		return err
	}

	if e.Type == TypeYandex && e.PIN == "" {
		return otp.ErrInvalidPIN
	}

	if e.Period <= 0 {
		return otp.ErrInvalidPeriod
	}

	if e.Digits <= 0 || e.Digits > otp.MaxDigits {
		return otp.ErrInvalidDigits
	}

	e.Secret = otp.NormalizeSecret(e.Secret)

	return nil
}

// GenerateAt calculates the entry's OTP code at the given timestamp
// (for HOTP, t is ignored and Counter is used).
//
//nolint:gocritic // Value receiver matches Label() and IsPinned().
func (e Entry) GenerateAt(t time.Time) (string, error) {
	switch e.EffectiveType() {
	case TypeHOTP:
		return otp.GenerateHOTP(e.Secret, e.Counter, e.Digits, e.Algorithm.HashFunc())
	case TypeSteam:
		return otp.GenerateSteamAt(e.Secret, e.Period, e.Digits, t)
	case TypeYandex:
		return otp.GenerateYandexAt(e.Secret, e.PIN, e.Period, e.Digits, t)
	case TypeMOTP:
		return otp.GenerateMOTPAt(e.Secret, e.PIN, e.Period, e.Digits, t)
	case TypeTOTP:
		return otp.GenerateTOTPAt(e.Secret, e.Period, e.Digits, e.Algorithm.HashFunc(), t)
	default:
		return otp.GenerateTOTPAt(e.Secret, e.Period, e.Digits, e.Algorithm.HashFunc(), t)
	}
}

// GenerateWithKeyAt calculates the entry's OTP code using a pre-decoded secret key.
// For mOTP, key is ignored because mOTP hashes the hex secret string directly.
//
//nolint:gocritic // Value receiver matches Label() and IsPinned().
func (e Entry) GenerateWithKeyAt(key []byte, t time.Time) (string, error) {
	switch e.EffectiveType() {
	case TypeHOTP:
		return otp.GenerateHOTPWithKey(key, e.Counter, e.Digits, e.Algorithm.HashFunc())
	case TypeSteam:
		return otp.GenerateSteamWithKey(key, e.Period, e.Digits, t)
	case TypeYandex:
		return otp.GenerateYandexWithKey(key, e.PIN, e.Period, e.Digits, t)
	case TypeMOTP:
		return otp.GenerateMOTPAt(e.Secret, e.PIN, e.Period, e.Digits, t)
	case TypeTOTP:
		return otp.GenerateTOTPWithKey(key, e.Period, e.Digits, e.Algorithm.HashFunc(), t)
	default:
		return otp.GenerateTOTPWithKey(key, e.Period, e.Digits, e.Algorithm.HashFunc(), t)
	}
}
