package account

import (
	"fmt"

	"github.com/ayoisaiah/fob/internal/otp"
)

// Scheme defines the parameter rules and defaults for an OTP type.
type Scheme struct {
	Type          Type
	FixedAlgo     Algorithm // empty when configurable
	DefaultDigits int
	MinDigits     int
	MaxDigits     int
	DefaultPeriod int
	TimeBased     bool
	NeedsPIN      bool
}

var schemeTable = map[Type]Scheme{
	TypeTOTP: {
		Type:          TypeTOTP,
		DefaultDigits: DefaultDigits,
		MinDigits:     otp.MinDigits,
		MaxDigits:     otp.MaxDigits,
		DefaultPeriod: DefaultPeriod,
		TimeBased:     true,
	},
	TypeHOTP: {
		Type:          TypeHOTP,
		DefaultDigits: DefaultDigits,
		MinDigits:     otp.MinDigits,
		MaxDigits:     otp.MaxDigits,
		TimeBased:     false,
	},
	TypeSteam: {
		Type:          TypeSteam,
		FixedAlgo:     AlgoSHA1,
		DefaultDigits: otp.SteamDigits,
		MinDigits:     1,
		MaxDigits:     otp.MaxDigits,
		DefaultPeriod: otp.SteamPeriod,
		TimeBased:     true,
	},
	TypeYandex: {
		Type:          TypeYandex,
		FixedAlgo:     AlgoSHA256,
		DefaultDigits: otp.YandexDigits,
		MinDigits:     1,
		MaxDigits:     otp.MaxDigits,
		DefaultPeriod: otp.YandexPeriod,
		TimeBased:     true,
		NeedsPIN:      true,
	},
}

// SchemeFor returns the Scheme rules for typ, defaulting unknown/empty types to TOTP.
func SchemeFor(typ Type) Scheme {
	if s, ok := schemeTable[typ]; ok {
		return s
	}

	return schemeTable[TypeTOTP]
}

// ValidateDigits reports an error wrapping otp.ErrInvalidDigits when digits is outside s's range.
func (s Scheme) ValidateDigits(digits int) error {
	if digits < s.MinDigits || digits > s.MaxDigits {
		return fmt.Errorf(
			"%w: must be between %d and %d",
			otp.ErrInvalidDigits,
			s.MinDigits,
			s.MaxDigits,
		)
	}

	return nil
}
