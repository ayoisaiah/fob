package config

import (
	"errors"
	"fmt"
	"strings"
)

// OTPType represents the OTP generation standard.
type OTPType string

const (
	TypeTOTP OTPType = "totp" // Standard Time-based (RFC 6238)
)

var errUnsupportedType = errors.New("unsupported OTP type (only totp is supported)")

// ParseType normalizes input strings and rejects non-TOTP types.
func ParseType(s string) (OTPType, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "totp":
		return TypeTOTP, nil
	default:
		return "", fmt.Errorf("%w: %s", errUnsupportedType, s)
	}
}
