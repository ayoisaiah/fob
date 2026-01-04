package config

import (
	"strings"

	"github.com/ayoisaiah/fob/internal/apperr"
)

// OTPType represents the OTP generation standard.
type OTPType string

const (
	TypeTOTP   OTPType = "totp"   // Standard Time-based (RFC 6238)
	TypeHOTP   OTPType = "hotp"   // Counter-based (RFC 4226)
	TypeSteam  OTPType = "steam"  // Valve's custom TOTP (5 chars, alphanumeric)
	TypeYandex OTPType = "yandex" // Yandex's custom TOTP (8 digits usually, pinned period)
	TypeMOTP   OTPType = "motp"   // Mobile-OTP (Legacy, distinct algo)
)

var errUnsupportedType = &apperr.Error{Message: "unsupported OTP type"}

// parseType normalizes input strings
func parseType(s string) (OTPType, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "totp":
		return TypeTOTP, nil
	case "hotp":
		return TypeHOTP, nil
	case "steam":
		return TypeSteam, nil
	case "yandex":
		return TypeYandex, nil
	case "motp":
		return TypeMOTP, nil
	default:
		return TypeTOTP, errUnsupportedType.WithCtx(s)
	}
}
