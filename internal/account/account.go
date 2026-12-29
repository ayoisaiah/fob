package account

import (
	"cmp"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"hash"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ayoisaiah/fob/internal/otp"
)

const (
	MaxIssuerLength  = 256
	MaxAccountLength = 256
	DefaultDigits    = 6
	DefaultPeriod    = 30
)

// Type identifies the OTP algorithm family for an account entry.
type Type string

const (
	TypeTOTP   Type = "totp"
	TypeHOTP   Type = "hotp"
	TypeSteam  Type = "steam"
	TypeYandex Type = "yandex"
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
		return "", errUnsupportedAlgorithm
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
	return SchemeFor(e.EffectiveType()).TimeBased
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
		return errEmptyIssuer
	}

	if err := ValidateLabelLength(e.Issuer, e.Account); err != nil {
		return err
	}

	if strings.IndexFunc(e.Label(), unicode.IsControl) >= 0 {
		return errInvalidLabel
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
	s := SchemeFor(e.EffectiveType())
	if s.FixedAlgo != "" {
		e.Algorithm = s.FixedAlgo
	} else {
		e.Algorithm = cmp.Or(e.Algorithm, AlgoSHA1)
	}

	e.Digits = cmp.Or(e.Digits, s.DefaultDigits)
	if s.TimeBased {
		e.Period = cmp.Or(e.Period, s.DefaultPeriod)
	} else {
		e.Period = 0
	}
}

func (e *Entry) normalizeByType() error {
	e.ApplyDefaults()

	s := SchemeFor(e.Type)
	if s.FixedAlgo == "" {
		algo, err := ParseAlgorithm(string(e.Algorithm))
		if err != nil {
			return err
		}

		e.Algorithm = algo
	}

	key, err := otp.DecodeSecret(e.Secret)
	if err != nil {
		return err
	}
	defer clear(key)

	normalizedSecret := otp.NormalizeSecret(e.Secret)
	if e.Type == TypeYandex {
		switch len(key) {
		case otp.YandexKeySize:
		case otp.YandexFullKeySize:
			normalizedSecret = otp.ShortenYandexSecret(normalizedSecret)
		default:
			return otp.ErrInvalidSecret
		}
	}

	if s.NeedsPIN && e.PIN == "" {
		return otp.ErrInvalidPIN
	}

	if s.TimeBased && e.Period <= 0 {
		return otp.ErrInvalidPeriod
	}

	if err := s.ValidateDigits(e.Digits); err != nil {
		return err
	}

	e.Secret = normalizedSecret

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
	case TypeTOTP:
		return otp.GenerateTOTPAt(e.Secret, e.Period, e.Digits, e.Algorithm.HashFunc(), t)
	default:
		return otp.GenerateTOTPAt(e.Secret, e.Period, e.Digits, e.Algorithm.HashFunc(), t)
	}
}

// SkippedEntry describes an entry left out during backup parsing or import.
type SkippedEntry struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

func stripControl(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}

		return r
	}, s)
}

// SafeEntryName formats an entry's display name for reports with control characters stripped.
func SafeEntryName(issuer, accountName string, index int) string {
	issuer = strings.TrimSpace(stripControl(issuer))
	accountName = strings.TrimSpace(stripControl(accountName))

	switch {
	case issuer != "" && accountName != "":
		return issuer + ":" + accountName
	case issuer != "":
		return issuer
	case accountName != "":
		return accountName
	default:
		return fmt.Sprintf("entry %d", index)
	}
}
