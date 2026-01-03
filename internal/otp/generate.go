package otp

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

// GenerateTOTP calculates a Time-based One-Time Password.
// secret: The Base32 string (e.g., "JBSWY3...")
// period: How often it rotates (usually 30s)
// digits: Length of code (usually 6)
func GenerateTOTP(secret string, period int, digits int) (string, error) {
	// 1. Decode the Secret
	// Standardize input: Upper case, remove spaces/padding
	cleanSecret := strings.ToUpper(strings.TrimSpace(secret))
	cleanSecret = strings.TrimRight(cleanSecret, "=")

	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).
		DecodeString(cleanSecret)
	if err != nil {
		// Fallback: Try standard padding if NoPadding fails
		key, err = base32.StdEncoding.DecodeString(cleanSecret)
		if err != nil {
			return "", fmt.Errorf("invalid base32 secret: %v", err)
		}
	}

	// 2. Calculate the Counter (Time Step)
	// T = (Current Unix Time - T0) / X
	// We assume T0 is 0.
	now := time.Now().Unix()
	counter := uint64(now) / uint64(period)

	// 3. Generate HOTP (HMAC-based OTP)
	return generateHOTP(key, counter, digits), nil
}

func generateHOTP(key []byte, counter uint64, digits int) string {
	// A. HMAC-SHA1
	h := hmac.New(sha1.New, key)
	binary.Write(h, binary.BigEndian, counter)
	hash := h.Sum(nil)

	// B. Dynamic Truncation
	// Take the last byte's lower 4 bits to find the offset
	offset := hash[len(hash)-1] & 0x0f

	// Read 4 bytes starting at offset
	// (mask the top bit to ensure it's a positive integer)
	binaryCode := binary.BigEndian.Uint32(hash[offset:]) & 0x7fffffff

	// C. Modulo to get the digits
	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	otp := binaryCode % mod

	// Format with leading zeros (e.g., 123 -> "000123")
	format := fmt.Sprintf("%%0%dd", digits)
	return fmt.Sprintf(format, otp)
}
