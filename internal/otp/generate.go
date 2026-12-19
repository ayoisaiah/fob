package otp

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"hash"
	"strconv"
	"strings"
	"time"
)

const (
	MinDigits = 6
	MaxDigits = 8
)

var (
	ErrEmptySecret   = errors.New("secret cannot be empty")
	ErrInvalidSecret = errors.New("invalid base32 secret")
	ErrInvalidPeriod = errors.New("period must be greater than 0")
	ErrInvalidDigits = errors.New("digits must be between 6 and 8")
	ErrInvalidTime   = errors.New("timestamp must not be negative")
)

// NormalizeSecret standardizes a Base32 secret by removing all whitespace,
// converting to uppercase, and stripping trailing padding.
func NormalizeSecret(secret string) string {
	var b strings.Builder
	b.Grow(len(secret))

	for _, r := range secret {
		switch r {
		case ' ', '\t', '\n', '\r':
			continue
		default:
			b.WriteRune(r)
		}
	}

	return strings.TrimRight(strings.ToUpper(b.String()), "=")
}

// DecodeSecret normalizes and decodes a Base32 secret.
// Returned errors intentionally omit the secret value.
func DecodeSecret(secret string) ([]byte, error) {
	clean := NormalizeSecret(secret)
	if clean == "" {
		return nil, ErrEmptySecret
	}

	encoding := base32.StdEncoding.WithPadding(base32.NoPadding)
	key, err := encoding.DecodeString(clean)
	// The decoder can silently discard an incomplete final group.
	if err != nil || len(key) == 0 || encoding.EncodedLen(len(key)) != len(clean) {
		return nil, ErrInvalidSecret
	}

	return key, nil
}

// ValidateParams validates the secret, period, and digit length for TOTP.
func ValidateParams(secret string, period, digits int) error {
	if _, err := DecodeSecret(secret); err != nil {
		return err
	}

	if period <= 0 {
		return ErrInvalidPeriod
	}

	if digits < MinDigits || digits > MaxDigits {
		return ErrInvalidDigits
	}

	return nil
}

// RemainingSeconds returns the number of seconds remaining in the current
// TOTP window for the given period and timestamp.
func RemainingSeconds(period int, t time.Time) int {
	if period <= 0 {
		return 0
	}

	rem := int(t.Unix() % int64(period))
	if rem < 0 {
		rem += period
	}

	return period - rem
}

// RemainingDuration returns the exact duration remaining in the current
// TOTP window for the given period and timestamp.
func RemainingDuration(period int, t time.Time) time.Duration {
	if period <= 0 {
		return 0
	}

	p := int64(period)

	rem := t.Unix() % p
	if rem < 0 {
		rem += p
	}

	return time.Duration(p-rem)*time.Second - time.Duration(t.Nanosecond())
}

// FormatCode splits a 6- or 8-digit code into readable groups (e.g. "123 456").
func FormatCode(code string) string {
	switch len(code) {
	case MinDigits:
		return code[:3] + " " + code[3:]
	case MaxDigits:
		return code[:4] + " " + code[4:]
	default:
		return code
	}
}

// GenerateTOTP calculates a Time-based One-Time Password for the current time.
func GenerateTOTP(
	secret string,
	period, digits int,
	hashFunc func() hash.Hash,
) (string, error) {
	return GenerateTOTPAt(secret, period, digits, hashFunc, time.Now())
}

// GenerateTOTPAt calculates a Time-based One-Time Password at the given timestamp.
func GenerateTOTPAt(
	secret string,
	period, digits int,
	hashFunc func() hash.Hash,
	t time.Time,
) (string, error) {
	if period <= 0 {
		return "", ErrInvalidPeriod
	}

	if digits < MinDigits || digits > MaxDigits {
		return "", ErrInvalidDigits
	}

	unixTime := t.Unix()
	if unixTime < 0 {
		return "", ErrInvalidTime
	}

	key, err := DecodeSecret(secret)
	if err != nil {
		return "", err
	}

	if hashFunc == nil {
		hashFunc = sha1.New
	}

	counter := uint64(unixTime) / uint64(period)

	return generateHOTP(key, counter, digits, hashFunc), nil
}

// GenerateTOTPWithKey calculates a TOTP code using a pre-decoded secret key.
func GenerateTOTPWithKey(
	key []byte,
	period, digits int,
	hashFunc func() hash.Hash,
	t time.Time,
) (string, error) {
	if period <= 0 {
		return "", ErrInvalidPeriod
	}

	if digits < MinDigits || digits > MaxDigits {
		return "", ErrInvalidDigits
	}

	unixTime := t.Unix()
	if unixTime < 0 {
		return "", ErrInvalidTime
	}

	if hashFunc == nil {
		hashFunc = sha1.New
	}

	return generateHOTP(key, uint64(unixTime)/uint64(period), digits, hashFunc), nil
}

func generateHOTP(
	key []byte,
	counter uint64,
	digits int,
	hashFunc func() hash.Hash,
) string {
	h := hmac.New(hashFunc, key)
	_ = binary.Write(h, binary.BigEndian, counter)
	sum := h.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	binaryCode := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff

	mod := uint32(1)
	for range digits {
		mod *= 10
	}

	code := binaryCode % mod

	var buf [MaxDigits]byte

	const decimalBase = 10

	raw := strconv.AppendUint(buf[:0], uint64(code), decimalBase)
	if len(raw) >= digits {
		return string(raw)
	}

	var out [MaxDigits]byte

	pad := digits - len(raw)
	for i := range pad {
		out[i] = '0'
	}

	copy(out[pad:], raw)

	return string(out[:digits])
}
