package account_test

import (
	"strings"
	"testing"

	"github.com/ayoisaiah/fob/internal/account"
)

const (
	validSecret = "JBSWY3DPEHPK3PXP"
	testGitHub  = "GitHub"
	testIssuer  = "ok"
)

func TestSafeEntryNameStripsControlChars(t *testing.T) {
	t.Parallel()

	cases := []struct {
		want  string
		entry account.Entry
		index int
	}{
		{
			entry: account.Entry{Issuer: "Foo\x1b[31m", Account: "bar\r\nfake"},
			index: 1,
			want:  "Foo[31m:barfake",
		},
		{
			entry: account.Entry{Issuer: "\n", Account: "bar\t"},
			index: 2,
			want:  "bar",
		},
		{
			entry: account.Entry{Issuer: "\x1b\r\n", Account: "\t"},
			index: 3,
			want:  "entry 3",
		},
	}

	for _, tc := range cases {
		if got := account.SafeEntryName(tc.entry.Issuer, tc.entry.Account, tc.index); got != tc.want {
			t.Errorf("SafeEntryName(%+v, %d) = %q, want %q", tc.entry, tc.index, got, tc.want)
		}
	}
}

func TestEntryNormalize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		wantErr string
		entry   account.Entry
		want    account.Entry
	}{
		{
			name: "fills defaults and trims/normalizes",
			entry: account.Entry{
				Issuer:  "  GitHub  ",
				Account: "  me  ",
				Secret:  " jbswy3dp ehpk3pxp= ",
			},
			want: account.Entry{
				Issuer:    testGitHub,
				Account:   "me",
				Secret:    validSecret,
				Type:      account.TypeTOTP,
				Algorithm: account.AlgoSHA1,
				Digits:    account.DefaultDigits,
				Period:    account.DefaultPeriod,
			},
		},
		{
			name: "preserves explicit valid values",
			entry: account.Entry{
				Issuer:    "AWS",
				Account:   "root",
				Secret:    validSecret,
				Algorithm: "sha-256",
				Digits:    8,
				Period:    60,
				PinOrder:  2,
			},
			want: account.Entry{
				Issuer:    "AWS",
				Account:   "root",
				Secret:    validSecret,
				Type:      account.TypeTOTP,
				Algorithm: account.AlgoSHA256,
				Digits:    8,
				Period:    60,
				PinOrder:  2,
			},
		},
		{
			name:    "empty issuer",
			entry:   account.Entry{Issuer: "   ", Secret: validSecret},
			wantErr: "issuer cannot be empty",
		},
		{
			name: "issuer too long",
			entry: account.Entry{
				Issuer: strings.Repeat("é", account.MaxIssuerLength+1),
				Secret: validSecret,
			},
			wantErr: "issuer cannot exceed",
		},
		{
			name: "account too long",
			entry: account.Entry{
				Issuer:  testIssuer,
				Account: strings.Repeat("a", account.MaxAccountLength+1),
				Secret:  validSecret,
			},
			wantErr: "account cannot exceed",
		},
		{
			name:    "control character in label",
			entry:   account.Entry{Issuer: "bad\nissuer", Secret: validSecret},
			wantErr: "invalid label",
		},
		{
			name:    "unsupported algorithm",
			entry:   account.Entry{Issuer: testIssuer, Secret: validSecret, Algorithm: "MD5"},
			wantErr: "unsupported hashing algorithm",
		},
		{
			name:    "invalid secret",
			entry:   account.Entry{Issuer: testIssuer, Secret: "!!!"},
			wantErr: "invalid base32 secret",
		},
		{
			name:    "empty secret",
			entry:   account.Entry{Issuer: testIssuer, Secret: ""},
			wantErr: "secret cannot be empty",
		},
		{
			name:    "digits too low",
			entry:   account.Entry{Issuer: testIssuer, Secret: validSecret, Digits: 5},
			wantErr: "must be between 6 and 8",
		},
		{
			name:    "digits too high",
			entry:   account.Entry{Issuer: testIssuer, Secret: validSecret, Digits: 9},
			wantErr: "must be between 6 and 8",
		},
		{
			name:    "negative period",
			entry:   account.Entry{Issuer: testIssuer, Secret: validSecret, Period: -30},
			wantErr: "period must be greater than 0",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			e := tc.entry
			err := e.Normalize()

			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("got err=%v, want substring %q", err, tc.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if e != tc.want {
				t.Fatalf("got %+v, want %+v", e, tc.want)
			}
		})
	}
}

func TestParseAlgorithm(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		in      string
		want    account.Algorithm
		wantErr bool
	}{
		{"", account.AlgoSHA1, false},
		{"sha1", account.AlgoSHA1, false},
		{"SHA-1", account.AlgoSHA1, false},
		{"sha256", account.AlgoSHA256, false},
		{"SHA-256", account.AlgoSHA256, false},
		{"sha512", account.AlgoSHA512, false},
		{"SHA-512", account.AlgoSHA512, false},
		{"md5", "", true},
	} {
		got, err := account.ParseAlgorithm(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("ParseAlgorithm(%q) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
			continue
		}

		if !tc.wantErr && got != tc.want {
			t.Errorf("ParseAlgorithm(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
