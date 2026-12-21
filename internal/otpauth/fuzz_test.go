package otpauth_test

import (
	"testing"

	"github.com/ayoisaiah/fob/internal/otpauth"
)

func FuzzParseURI(f *testing.F) {
	seeds := []string{
		"otpauth://totp/GitHub:alice?secret=JBSWY3DPEHPK3PXP&issuer=GitHub",
		"otpauth://hotp/Example:bob?secret=GEZDGNBVGY3TQOJQ&counter=0&digits=6",
		"otpauth://totp/Steam:user?secret=JBSWY3DPEHPK3PXP&encoder=steam&digits=5",
		"otpauth://totp/Yandex:user?secret=JBSWY3DPEHPK3PXP&encoder=yandex&pin=1234",
		"otpauth-migration://offline?data=CjEKCkhlbGxvId6tvu8SGEV4YW1wbGU6YWxpY2VAZ29vZ2xlLmNvbRoHRXhhbXBsZSABKAEwAg==",
		"",
		"://invalid",
		"otpauth://unknown/a?secret=AAA",
	}

	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(_ *testing.T, raw string) {
		_, _ = otpauth.ParseURI(raw)
	})
}
