package vault

import (
	"strings"

	"github.com/ayoisaiah/fob/internal/apperr"
)

// Type represents the OTP generation standard.
type Type string

const (
	TypeTOTP   Type = "TOTP"   // Standard Time-based (RFC 6238)
	TypeHOTP   Type = "HOTP"   // Counter-based (RFC 4226)
	TypeSteam  Type = "STEAM"  // Valve's custom TOTP (5 chars, alphanumeric)
	TypeYandex Type = "YANDEX" // Yandex's custom TOTP (8 digits usually, pinned period)
	TypeMOTP   Type = "MOTP"   // Mobile-OTP (Legacy, distinct algo)
)

var errUnsupportedType = &apperr.Error{Message: "unsupported OTP type"}

// ParseType normalizes input strings.
func ParseType(s string) (Type, error) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "", "TOTP":
		return TypeTOTP, nil
	case "HOTP":
		return TypeHOTP, nil
	case "STEAM":
		return TypeSteam, nil
	case "YANDEX":
		return TypeYandex, nil
	case "MOTP":
		return TypeMOTP, nil
	default:
		return TypeTOTP, errUnsupportedType.WithCtx(s)
	}
}
