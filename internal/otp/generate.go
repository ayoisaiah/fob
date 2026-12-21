package otp

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash"
	"strconv"
	"strings"
	"time"
)

const (
	MinDigits    = 6
	MaxDigits    = 8
	SteamDigits  = 5
	SteamPeriod  = 30
	YandexDigits = 8
	YandexPeriod = 30
	MOTPDigits   = 6
	MOTPPeriod   = 10

	steamAlphabet = "23456789BCDFGHJKMNPQRTVWXY"
)

var (
	ErrEmptySecret   = errors.New("secret cannot be empty")
	ErrInvalidSecret = errors.New("invalid base32 secret")
	ErrInvalidPIN    = errors.New("PIN cannot be empty")
	ErrInvalidPeriod = errors.New("period must be greater than 0")
	ErrInvalidDigits = errors.New("digits must be between 6 and 8")
	ErrInvalidTime   = errors.New("timestamp must not be negative")
)

func stripWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	for _, r := range s {
		switch r {
		case ' ', '\t', '\n', '\r':
			continue
		default:
			b.WriteRune(r)
		}
	}

	return b.String()
}

// NormalizeSecret standardizes a Base32 secret by removing all whitespace,
// converting to uppercase, and stripping trailing padding.
func NormalizeSecret(secret string) string {
	return strings.TrimRight(strings.ToUpper(stripWhitespace(secret)), "=")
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

// DecodeHexSecret normalizes and decodes a hexadecimal secret (used by mOTP).
// Returned errors intentionally omit the secret value.
func DecodeHexSecret(secret string) ([]byte, error) {
	clean := NormalizeHexSecret(secret)
	if clean == "" {
		return nil, ErrEmptySecret
	}

	key, err := hex.DecodeString(clean)
	if err != nil || len(key) == 0 {
		return nil, errors.New("invalid hex secret")
	}

	return key, nil
}

// NormalizeHexSecret removes whitespace and lowercases a hex secret.
func NormalizeHexSecret(secret string) string {
	return strings.ToLower(stripWhitespace(secret))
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

// ValidateHOTPParams validates the secret and digit length for HOTP.
func ValidateHOTPParams(secret string, digits int) error {
	if _, err := DecodeSecret(secret); err != nil {
		return err
	}

	if digits < MinDigits || digits > MaxDigits {
		return ErrInvalidDigits
	}

	return nil
}

// ValidateMOTPParams validates the hex secret, PIN, period, and digit length for mOTP.
func ValidateMOTPParams(secret, pin string, period, digits int) error {
	if _, err := DecodeHexSecret(secret); err != nil {
		return err
	}

	if strings.TrimSpace(pin) == "" {
		return ErrInvalidPIN
	}

	if period <= 0 {
		return ErrInvalidPeriod
	}

	if digits <= 0 || digits > MaxDigits {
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
	key, err := DecodeSecret(secret)
	if err != nil {
		return "", err
	}

	return GenerateTOTPWithKey(key, period, digits, hashFunc, t)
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

// GenerateHOTP calculates a counter-based One-Time Password (RFC 4226).
func GenerateHOTP(
	secret string,
	counter uint64,
	digits int,
	hashFunc func() hash.Hash,
) (string, error) {
	key, err := DecodeSecret(secret)
	if err != nil {
		return "", err
	}

	return GenerateHOTPWithKey(key, counter, digits, hashFunc)
}

// GenerateHOTPWithKey calculates a counter-based OTP using a pre-decoded secret key.
func GenerateHOTPWithKey(
	key []byte,
	counter uint64,
	digits int,
	hashFunc func() hash.Hash,
) (string, error) {
	if digits < MinDigits || digits > MaxDigits {
		return "", ErrInvalidDigits
	}

	if hashFunc == nil {
		hashFunc = sha1.New
	}

	return generateHOTP(key, counter, digits, hashFunc), nil
}

// GenerateSteamAt calculates a Steam Guard code at the given timestamp.
func GenerateSteamAt(secret string, period, digits int, t time.Time) (string, error) {
	key, err := DecodeSecret(secret)
	if err != nil {
		return "", err
	}

	return GenerateSteamWithKey(key, period, digits, t)
}

// GenerateSteamWithKey calculates a Steam Guard code using a pre-decoded secret key.
func GenerateSteamWithKey(key []byte, period, digits int, t time.Time) (string, error) {
	if period <= 0 {
		return "", ErrInvalidPeriod
	}

	if digits <= 0 {
		digits = SteamDigits
	}

	unixTime := t.Unix()
	if unixTime < 0 {
		return "", ErrInvalidTime
	}

	code := hotpTruncate(key, uint64(unixTime)/uint64(period), sha1.New)
	alphabetLen := uint32(len(steamAlphabet))

	out := make([]byte, digits)
	for i := range digits {
		out[i] = steamAlphabet[code%alphabetLen]
		code /= alphabetLen
	}

	return string(out), nil
}

// GenerateYandexAt calculates a Yandex.Key OTP code at the given timestamp.
func GenerateYandexAt(secret, pin string, period, digits int, t time.Time) (string, error) {
	key, err := DecodeSecret(secret)
	if err != nil {
		return "", err
	}

	return GenerateYandexWithKey(key, pin, period, digits, t)
}

// GenerateYandexWithKey calculates a Yandex.Key OTP code using a pre-decoded secret key.
func GenerateYandexWithKey(
	key []byte,
	pin string,
	period, digits int,
	t time.Time,
) (string, error) {
	if strings.TrimSpace(pin) == "" {
		return "", ErrInvalidPIN
	}

	if period <= 0 {
		return "", ErrInvalidPeriod
	}

	if digits <= 0 {
		digits = YandexDigits
	}

	unixTime := t.Unix()
	if unixTime < 0 {
		return "", ErrInvalidTime
	}

	pinBytes := []byte(pin)
	keyInput := make([]byte, 0, len(pinBytes)+len(key))
	keyInput = append(keyInput, pinBytes...)
	keyInput = append(keyInput, key...)

	keyHash := sha256.Sum256(keyInput)

	hmacKey := keyHash[:]
	if len(hmacKey) > 0 && hmacKey[0] == 0 {
		hmacKey = hmacKey[1:]
	}

	h := hmac.New(sha256.New, hmacKey)
	_ = binary.Write(h, binary.BigEndian, uint64(unixTime)/uint64(period))
	sum := h.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	slice := binary.BigEndian.Uint64(sum[offset:offset+8]) & 0x7fffffffffffffff

	const base = 26

	out := make([]byte, digits)
	for i := digits - 1; i >= 0; i-- {
		out[i] = byte('a' + (slice % base))
		slice /= base
	}

	return string(out), nil
}

// GenerateMOTPAt calculates a Mobile-OTP (mOTP) code at the given timestamp.
func GenerateMOTPAt(secret, pin string, period, digits int, t time.Time) (string, error) {
	if _, err := DecodeHexSecret(secret); err != nil {
		return "", err
	}

	cleanSecret := NormalizeHexSecret(secret)

	if strings.TrimSpace(pin) == "" {
		return "", ErrInvalidPIN
	}

	if period <= 0 {
		return "", ErrInvalidPeriod
	}

	if digits <= 0 {
		digits = MOTPDigits
	}

	unixTime := t.Unix()
	if unixTime < 0 {
		return "", ErrInvalidTime
	}

	step := strconv.FormatInt(unixTime/int64(period), 10)

	sum := md5.Sum([]byte(step + cleanSecret + pin))
	hexSum := hex.EncodeToString(sum[:])

	if digits > len(hexSum) {
		digits = len(hexSum)
	}

	return hexSum[:digits], nil
}

const hotpTruncateMask = 0x7fffffff

func hotpTruncate(key []byte, counter uint64, hashFunc func() hash.Hash) uint32 {
	h := hmac.New(hashFunc, key)
	_ = binary.Write(h, binary.BigEndian, counter)
	sum := h.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f

	return binary.BigEndian.Uint32(sum[offset:offset+4]) & hotpTruncateMask
}

func generateHOTP(
	key []byte,
	counter uint64,
	digits int,
	hashFunc func() hash.Hash,
) string {
	binaryCode := hotpTruncate(key, counter, hashFunc)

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
