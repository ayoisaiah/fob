package otp_test

import (
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"errors"
	"hash"
	"strings"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/internal/otp"
)

func TestGenerateTOTPAt_RFC6238Vectors(t *testing.T) {
	t.Parallel()

	// RFC 6238 Appendix B test secrets
	secretSHA1 := base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))
	secretSHA256 := base32.StdEncoding.EncodeToString([]byte("12345678901234567890123456789012"))
	secretSHA512 := base32.StdEncoding.EncodeToString(
		[]byte("1234567890123456789012345678901234567890123456789012345678901234"),
	)

	cases := []struct {
		hashFunc func() hash.Hash
		name     string
		secret   string
		want     string
		unix     int64
	}{
		{name: "SHA1 t=59", unix: 59, secret: secretSHA1, hashFunc: sha1.New, want: "94287082"},
		{
			name:     "SHA256 t=59",
			unix:     59,
			secret:   secretSHA256,
			hashFunc: sha256.New,
			want:     "46119246",
		},
		{
			name:     "SHA512 t=59",
			unix:     59,
			secret:   secretSHA512,
			hashFunc: sha512.New,
			want:     "90693936",
		},

		{
			name:     "SHA1 t=1111111109",
			unix:     1111111109,
			secret:   secretSHA1,
			hashFunc: sha1.New,
			want:     "07081804",
		},
		{
			name:     "SHA256 t=1111111109",
			unix:     1111111109,
			secret:   secretSHA256,
			hashFunc: sha256.New,
			want:     "68084774",
		},
		{
			name:     "SHA512 t=1111111109",
			unix:     1111111109,
			secret:   secretSHA512,
			hashFunc: sha512.New,
			want:     "25091201",
		},

		{
			name:     "SHA1 t=1111111111",
			unix:     1111111111,
			secret:   secretSHA1,
			hashFunc: sha1.New,
			want:     "14050471",
		},
		{
			name:     "SHA256 t=1111111111",
			unix:     1111111111,
			secret:   secretSHA256,
			hashFunc: sha256.New,
			want:     "67062674",
		},
		{
			name:     "SHA512 t=1111111111",
			unix:     1111111111,
			secret:   secretSHA512,
			hashFunc: sha512.New,
			want:     "99943326",
		},

		{
			name:     "SHA1 t=1234567890",
			unix:     1234567890,
			secret:   secretSHA1,
			hashFunc: sha1.New,
			want:     "89005924",
		},
		{
			name:     "SHA256 t=1234567890",
			unix:     1234567890,
			secret:   secretSHA256,
			hashFunc: sha256.New,
			want:     "91819424",
		},
		{
			name:     "SHA512 t=1234567890",
			unix:     1234567890,
			secret:   secretSHA512,
			hashFunc: sha512.New,
			want:     "93441116",
		},

		{
			name:     "SHA1 t=2000000000",
			unix:     2000000000,
			secret:   secretSHA1,
			hashFunc: sha1.New,
			want:     "69279037",
		},
		{
			name:     "SHA256 t=2000000000",
			unix:     2000000000,
			secret:   secretSHA256,
			hashFunc: sha256.New,
			want:     "90698825",
		},
		{
			name:     "SHA512 t=2000000000",
			unix:     2000000000,
			secret:   secretSHA512,
			hashFunc: sha512.New,
			want:     "38618901",
		},

		{
			name:     "SHA1 t=20000000000",
			unix:     20000000000,
			secret:   secretSHA1,
			hashFunc: sha1.New,
			want:     "65353130",
		},
		{
			name:     "SHA256 t=20000000000",
			unix:     20000000000,
			secret:   secretSHA256,
			hashFunc: sha256.New,
			want:     "77737706",
		},
		{
			name:     "SHA512 t=20000000000",
			unix:     20000000000,
			secret:   secretSHA512,
			hashFunc: sha512.New,
			want:     "47863826",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := otp.GenerateTOTPAt(tc.secret, 30, 8, tc.hashFunc, time.Unix(tc.unix, 0))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGenerateTOTPAt_EdgeCases(t *testing.T) {
	t.Parallel()

	// Leading zeros preserved (t=1111111109, 8 digits -> 07081804)
	secret := base32.StdEncoding.EncodeToString([]byte("12345678901234567890"))

	got, err := otp.GenerateTOTPAt(secret, 30, 8, sha1.New, time.Unix(1111111109, 0))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if got != "07081804" {
		t.Errorf("leading zero not preserved: got %q", got)
	}

	// 6 digits and 7 digits
	code6, err := otp.GenerateTOTPAt(secret, 30, 6, sha1.New, time.Unix(59, 0))
	if err != nil {
		t.Fatalf("6 digits error: %v", err)
	}

	if code6 != "287082" {
		t.Errorf("6 digits: got %q, want %q", code6, "287082")
	}

	code7, err := otp.GenerateTOTPAt(secret, 30, 7, sha1.New, time.Unix(59, 0))
	if err != nil {
		t.Fatalf("7 digits error: %v", err)
	}

	if code7 != "4287082" {
		t.Errorf("7 digits: got %q, want %q", code7, "4287082")
	}

	// Rollover boundary: t=29 and t=30 should differ (or belong to windows 0 and 1)
	c29, _ := otp.GenerateTOTPAt("JBSWY3DPEHPK3PXP", 30, 6, sha1.New, time.Unix(29, 0))
	c0, _ := otp.GenerateTOTPAt("JBSWY3DPEHPK3PXP", 30, 6, sha1.New, time.Unix(0, 0))
	c30, _ := otp.GenerateTOTPAt("JBSWY3DPEHPK3PXP", 30, 6, sha1.New, time.Unix(30, 0))

	if c29 != c0 {
		t.Errorf("expected same code within window [0, 30): %q vs %q", c0, c29)
	}

	if c30 == c29 {
		t.Errorf("expected rollover at t=30, got identical code %q", c30)
	}

	// Custom period (60s): t=59 still in window 0
	cCustom0, _ := otp.GenerateTOTPAt("JBSWY3DPEHPK3PXP", 60, 6, sha1.New, time.Unix(0, 0))

	cCustom59, _ := otp.GenerateTOTPAt("JBSWY3DPEHPK3PXP", 60, 6, sha1.New, time.Unix(59, 0))
	if cCustom0 != cCustom59 {
		t.Errorf(
			"custom 60s period: expected same code at 0 and 59, got %q vs %q",
			cCustom0,
			cCustom59,
		)
	}

	// Nil hashFunc defaults to SHA-1
	cNil, err := otp.GenerateTOTPAt(secret, 30, 8, nil, time.Unix(59, 0))
	if err != nil {
		t.Fatalf("nil hashFunc error: %v", err)
	}

	if cNil != "94287082" {
		t.Errorf("nil hashFunc: got %q, want 94287082", cNil)
	}
}

func TestSecretNormalizationAndValidation(t *testing.T) {
	t.Parallel()

	// Lowercase, spaces, tabs, padding all normalize to the same code
	raw := "  jbsw y3dp\tehp k3px p=== \n"

	norm := otp.NormalizeSecret(raw)
	if norm != "JBSWY3DPEHPK3PXP" {
		t.Errorf("otp.NormalizeSecret(%q) = %q", raw, norm)
	}

	c1, err := otp.GenerateTOTPAt(raw, 30, 6, sha1.New, time.Unix(123456, 0))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	c2, err := otp.GenerateTOTPAt("JBSWY3DPEHPK3PXP", 30, 6, sha1.New, time.Unix(123456, 0))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if c1 != c2 {
		t.Errorf("normalized secret mismatch: %q vs %q", c1, c2)
	}

	// Invalid secrets must fail and must NOT leak the secret in the error message
	badSecret := "!!!!!SUPERSECRET"
	if _, err := otp.GenerateTOTPAt(badSecret, 30, 6, nil, time.Unix(0, 0)); err == nil {
		t.Fatal("expected error for invalid base32 secret")
	} else if strings.Contains(err.Error(), badSecret) || strings.Contains(err.Error(), "SUPERSECRET") {
		t.Errorf("error leaked secret: %v", err)
	}

	if _, err := otp.GenerateTOTPAt("   ", 30, 6, nil, time.Unix(0, 0)); err == nil {
		t.Fatal("expected error for empty secret")
	}

	if _, err := otp.GenerateTOTPAt("JBSWY3DPEHPK3PXP", 0, 6, nil, time.Unix(0, 0)); err == nil {
		t.Fatal("expected error for zero period")
	}

	if _, err := otp.GenerateTOTPAt("JBSWY3DPEHPK3PXP", -5, 6, nil, time.Unix(0, 0)); err == nil {
		t.Fatal("expected error for negative period")
	}

	if _, err := otp.GenerateTOTPAt("JBSWY3DPEHPK3PXP", 30, 5, nil, time.Unix(0, 0)); err == nil {
		t.Fatal("expected error for 5 digits")
	}

	if _, err := otp.GenerateTOTPAt("JBSWY3DPEHPK3PXP", 30, 9, nil, time.Unix(0, 0)); err == nil {
		t.Fatal("expected error for 9 digits")
	}
}

func TestRemainingSecondsAndFormatCode(t *testing.T) {
	t.Parallel()

	if got := otp.RemainingSeconds(30, time.Unix(0, 0)); got != 30 {
		t.Errorf("t=0: got %d, want 30", got)
	}

	if got := otp.RemainingSeconds(30, time.Unix(6, 0)); got != 24 {
		t.Errorf("t=6: got %d, want 24", got)
	}

	if got := otp.RemainingSeconds(30, time.Unix(29, 0)); got != 1 {
		t.Errorf("t=29: got %d, want 1", got)
	}

	if got := otp.RemainingSeconds(0, time.Unix(10, 0)); got != 0 {
		t.Errorf("period=0: got %d, want 0", got)
	}

	if got := otp.FormatCode("123456"); got != "123 456" {
		t.Errorf("otp.FormatCode(123456) = %q", got)
	}

	if got := otp.FormatCode("12345678"); got != "1234 5678" {
		t.Errorf("otp.FormatCode(12345678) = %q", got)
	}
}

func TestRemainingDuration(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		t      time.Time
		name   string
		period int
		want   time.Duration
	}{
		{name: "window start", period: 30, t: time.Unix(0, 0), want: 30 * time.Second},
		{name: "exact boundary", period: 30, t: time.Unix(25, 0), want: 5 * time.Second},
		{name: "sub-second", period: 30, t: time.Unix(25, 500_000_000), want: 4500 * time.Millisecond},
		{name: "final nanosecond", period: 30, t: time.Unix(29, 999_999_999), want: time.Nanosecond},
		{name: "zero period", period: 0, t: time.Unix(10, 0), want: 0},
		{name: "negative unix", period: 30, t: time.Unix(-1, 0), want: time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := otp.RemainingDuration(tc.period, tc.t); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestIncompleteBase32(t *testing.T) {
	t.Parallel()

	for _, secret := range []string{"A", "AAA", "AAAAAA", "JBSWY3DPA", "JBSWY3DPAAA", "JBSWY3DPAAAAAA"} {
		if _, err := otp.GenerateTOTPAt(secret, 30, 6, nil, time.Unix(0, 0)); !errors.Is(
			err,
			otp.ErrInvalidSecret,
		) {
			t.Errorf("length %d: expected invalid secret, got %v", len(secret), err)
		}
	}
}

func TestGenerateHOTP_RFC4226Vectors(t *testing.T) {
	t.Parallel()

	// RFC 4226 test secret for ASCII digits 12345678901234567890.
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

	want := []string{
		"755224",
		"287082",
		"359152",
		"969429",
		"338314",
		"254676",
		"287922",
		"162583",
		"399871",
		"520489",
	}

	for counter, expected := range want {
		got, err := otp.GenerateHOTP(secret, uint64(counter), 6, sha1.New)
		if err != nil {
			t.Fatalf("counter %d: unexpected error: %v", counter, err)
		}

		if got != expected {
			t.Errorf("counter %d: got %s, want %s", counter, got, expected)
		}
	}
}

func TestGenerateSteamAt(t *testing.T) {
	t.Parallel()

	const alphabet = "23456789BCDFGHJKMNPQRTVWXY"

	got, err := otp.GenerateSteamAt("JBSWY3DPEHPK3PXP", 30, 5, time.Unix(1700000000, 0))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(got) != 5 {
		t.Fatalf("len(got)=%d, want 5 (%q)", len(got), got)
	}

	for _, r := range got {
		if !containsRune(alphabet, r) {
			t.Fatalf("invalid steam character %q in %q", r, got)
		}
	}

	// Deterministic for same time window.
	got2, err := otp.GenerateSteamAt("JBSWY3DPEHPK3PXP", 30, 5, time.Unix(1700000005, 0))
	if err != nil || got2 != got {
		t.Fatalf("expected deterministic output in same window: %q vs %q (%v)", got, got2, err)
	}
}

func TestGenerateYandexAt(t *testing.T) {
	t.Parallel()

	// Aegis Authenticator test vectors (8 characters, 30-second period).
	vectors := []struct {
		pin    string
		secret string
		want   string
		unix   int64
	}{
		{
			pin:    "5239",
			secret: "6SB2IKNM6OBZPAVBVTOHDKS4FAAAAAAADFUTQMBTRY",
			want:   "umozdicq",
			unix:   1641559648,
		},
		{
			pin:    "7586",
			secret: "LA2V6KMCGYMWWVEW64RNP3JA3IAAAAAAHTSG4HRZPI",
			want:   "oactmacq",
			unix:   1581064020,
		},
		{
			pin:    "7586",
			secret: "LA2V6KMCGYMWWVEW64RNP3JA3IAAAAAAHTSG4HRZPI",
			want:   "wemdwrix",
			unix:   1581090810,
		},
		{
			pin:    "5210481216086702",
			secret: "JBGSAU4G7IEZG6OY4UAXX62JU4AAAAAAHTSG4HXU3M",
			want:   "dfrpywob",
			unix:   1581091469,
		},
		{
			pin:    "5210481216086702",
			secret: "JBGSAU4G7IEZG6OY4UAXX62JU4AAAAAAHTSG4HXU3M",
			want:   "vunyprpd",
			unix:   1581093059,
		},
	}

	for _, tc := range vectors {
		ts := time.Unix(tc.unix, 0)

		got, err := otp.GenerateYandexAt(tc.secret, tc.pin, 30, 8, ts)
		if err != nil {
			t.Fatalf("GenerateYandexAt(26-byte, %d): %v", tc.unix, err)
		}

		if got != tc.want {
			t.Fatalf("GenerateYandexAt(26-byte, %d) = %q, want %q", tc.unix, got, tc.want)
		}

		short := otp.ShortenYandexSecret(tc.secret)
		if short == tc.secret {
			t.Fatalf("ShortenYandexSecret(%q) did not shorten 26-byte secret", tc.secret)
		}

		gotShort, err := otp.GenerateYandexAt(short, tc.pin, 30, 8, ts)
		if err != nil {
			t.Fatalf("GenerateYandexAt(16-byte, %d): %v", tc.unix, err)
		}

		if gotShort != tc.want {
			t.Fatalf("GenerateYandexAt(16-byte, %d) = %q, want %q", tc.unix, gotShort, tc.want)
		}
	}

	if _, err := otp.GenerateYandexAt("JBSWY3DPEHPK3PXP", "1234", 30, 8, time.Unix(1700000000, 0)); !errors.Is(
		err,
		otp.ErrInvalidSecret,
	) {
		t.Fatalf("expected ErrInvalidSecret for 10-byte secret, got %v", err)
	}

	if _, err := otp.GenerateYandexAt("GEZDGNBVGY3TQOJQGEZDGNBVGY", "", 30, 8, time.Unix(1700000000, 0)); !errors.Is(
		err,
		otp.ErrInvalidPIN,
	) {
		t.Fatalf("expected ErrInvalidPIN for empty PIN, got %v", err)
	}
}

func containsRune(s string, target rune) bool {
	for _, r := range s {
		if r == target {
			return true
		}
	}

	return false
}
