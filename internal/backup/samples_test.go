package backup_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/internal/backup"
)

// samplesUnixTime is the moment at which every expected code below was worked out.
const (
	samplesUnixTime = 1_700_000_000
	samplePassword  = "test"

	sampleAirCanada     = "Air Canada:Benjamin hotp SHA256 digits=7 period=0 counter=50 code=4444976"
	sampleAirbnb        = "Airbnb:Elijah totp SHA512 digits=8 period=50 counter=0 code=65516786"
	sampleBoeing        = "Boeing:Sophia steam SHA1 digits=5 period=30 counter=0 code=747JR"
	sampleDeno          = "Deno:Mason totp SHA1 digits=6 period=30 counter=0 code=790195"
	sampleIssuu         = "Issuu:James hotp SHA1 digits=6 period=0 counter=1 code=253717"
	sampleSPDX          = "SPDX:James totp SHA256 digits=7 period=20 counter=0 code=9993814"
	sampleWWE           = "WWE:Mason hotp SHA512 digits=8 period=0 counter=10300 code=24622277"
	sampleLongPeriod    = "Long:Period totp SHA1 digits=6 period=60 counter=0 code=440725"
	sampleNoIssuerColon = "NoIssuer:NoIssuer totp SHA1 digits=6 period=30 counter=0 code=961004"
	sampleSha256        = "Sha:256 totp SHA256 digits=6 period=30 counter=0 code=414410"
	sampleSha512        = "Sha:512 totp SHA512 digits=6 period=30 counter=0 code=228515"
	sampleStandardTotp  = "Standard:Totp totp SHA1 digits=6 period=30 counter=0 code=548791"
)

// sharedSample lists the accounts that most of the Aegis sample files have in common.
// Codes come from an independent implementation, so a shared mistake in fob's own
// reader and writer can't hide here.
var sharedSample = []string{
	sampleAirCanada,
	sampleAirbnb,
	sampleBoeing,
	sampleDeno,
	sampleIssuu,
	sampleSPDX,
	sampleWWE,
}

func TestAppSamples(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		file    string
		want    []string
		leftOut []string
		slow    bool
	}{
		{file: "aegis_plain.json", want: sharedSample},
		{file: "aegis_encrypted.json", want: sharedSample},
		{file: "andotp_plain.json", want: sharedSample},
		{file: "andotp_encrypted.bin", want: sharedSample},
		{file: "ente_plain.txt", want: sharedSample},
		{file: "otpauth.txt", want: sharedSample},
		{file: "stratum.json", want: sharedSample},
		{
			file: "2fas_4.0.0.2fas",
			want: []string{
				sampleAirCanada,
				sampleAirbnb,
				sampleDeno,
				sampleIssuu,
				sampleSPDX,
				sampleWWE,
			},
		},
		{
			file: "2fas_5.1.0.2fas",
			want: []string{
				sampleAirCanada,
				sampleBoeing,
				sampleDeno,
				sampleIssuu,
				sampleWWE,
			},
		},
		{
			file: "bitwarden.json",
			want: []string{
				sampleAirbnb,
				sampleDeno,
				sampleSPDX,
				"Test Steam steam SHA1 digits=5 period=30 counter=0 code=747JR",
			},
		},
		{
			file: "bitwarden_authenticator.json",
			want: []string{
				sampleLongPeriod,
				sampleNoIssuerColon,
				sampleSha256,
				sampleSha512,
				sampleStandardTotp,
			},
			leftOut: []string{"Many"}, // 9 digits
		},
		{
			// Ente derives this key with 1 GiB of memory, so skip it with -short.
			file: "ente_encrypted.json",
			slow: true,
			want: []string{
				sampleLongPeriod,
				sampleNoIssuerColon,
				sampleSha256,
				sampleSha512,
				"Standard:Hotp hotp SHA1 digits=6 period=0 counter=10 code=651512",
				sampleStandardTotp,
			},
			leftOut: []string{"line 2"}, // 9 digits
		},
		{
			file: "freeotp_plus.json",
			want: []string{
				"Air Canada:Benjamin hotp SHA256 digits=7 period=0 counter=49 code=5358397",
				sampleAirbnb,
				sampleDeno,
				"Issuu:James hotp SHA1 digits=6 period=0 counter=0 code=807647",
				sampleSPDX,
				"WWE:Mason hotp SHA512 digits=8 period=0 counter=10299 code=93504581",
			},
		},
		{
			file: "google_authenticator.txt",
			want: []string{
				"Long:Period totp SHA1 digits=6 period=30 counter=0 code=045963",
				"NoIssuer totp SHA1 digits=6 period=30 counter=0 code=961004",
				sampleSha256,
				sampleSha512,
				sampleStandardTotp,
			},
			leftOut: []string{"Standard:Hotp"},
		},
		{
			// Every other account in this file is in the Recycle Bin.
			file: "keepassxc.xml",
			want: []string{
				sampleSha512,
				sampleStandardTotp,
			},
		},
	} {
		t.Run(tc.file, func(t *testing.T) {
			t.Parallel()

			if tc.slow && testing.Short() {
				t.Skip("uses 1 GiB of memory")
			}

			data, err := os.ReadFile(filepath.Join("testdata", "samples", tc.file))
			if err != nil {
				t.Fatal(err)
			}

			password := func() (string, error) { return samplePassword, nil }

			entries, skipped, err := backup.Parse(data, backup.FormatAuto, password)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}

			got := make([]string, len(entries))

			for i := range entries {
				e := &entries[i]

				code, err := e.GenerateAt(time.Unix(samplesUnixTime, 0))
				if err != nil {
					t.Fatalf("%s: %v", e.Label(), err)
				}

				got[i] = fmt.Sprintf(
					"%s %s %s digits=%d period=%d counter=%d code=%s",
					e.Label(), e.EffectiveType(), e.Algorithm, e.Digits, e.Period, e.Counter, code,
				)
			}

			slices.Sort(got)

			if !slices.Equal(got, tc.want) {
				t.Errorf("accounts:\n got %q\nwant %q", got, tc.want)
			}

			leftOut := make([]string, len(skipped))
			for i, s := range skipped {
				leftOut[i] = s.Name
			}

			if !slices.Equal(leftOut, tc.leftOut) {
				t.Errorf("left out %q, want %q", leftOut, tc.leftOut)
			}
		})
	}
}
