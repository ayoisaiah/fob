package config_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/pkg/config"
)

const (
	testGitHubIssuer = "GitHub"
	testBackupSecret = "JBSWY3DPEHPK3PXP"
)

func TestParseBackupFormat(t *testing.T) {
	t.Parallel()

	cases := []struct {
		raw       string
		want      config.BackupFormat
		allowAuto bool
		wantErr   bool
	}{
		{raw: "", allowAuto: true, want: config.FormatAuto},
		{raw: "auto", allowAuto: true, want: config.FormatAuto},
		{raw: "", allowAuto: false, wantErr: true},
		{raw: "auto", allowAuto: false, wantErr: true},
		{raw: "uri", allowAuto: false, want: config.FormatOTPAuth},
		{raw: "authenticator-pro", allowAuto: false, want: config.FormatStratum},
		{raw: "aegis", allowAuto: false, want: config.FormatAegis},
		{raw: "twofas", allowAuto: false, want: config.Format2FAS},
		{raw: "otpauth-migration", allowAuto: false, want: config.FormatGoogle},
		{raw: "bitwarden", allowAuto: false, want: config.FormatBitwarden},
		{raw: "fob", allowAuto: false, want: config.FormatFob},
		{raw: "unknown", allowAuto: true, wantErr: true},
	}

	for _, tc := range cases {
		got, err := config.ParseBackupFormat(tc.raw, tc.allowAuto)
		if (err != nil) != tc.wantErr {
			t.Errorf(
				"ParseBackupFormat(%q, %v) err=%v, wantErr=%v",
				tc.raw,
				tc.allowAuto,
				err,
				tc.wantErr,
			)

			continue
		}

		if got != tc.want {
			t.Errorf("ParseBackupFormat(%q, %v) = %q, want %q", tc.raw, tc.allowAuto, got, tc.want)
		}
	}
}

func TestFormatAndParseBackupRoundTrip(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	entries := []config.NewOpts{
		{
			Issuer:    testGitHubIssuer,
			Account:   "work@example.com",
			Secret:    testBackupSecret,
			Type:      config.TypeTOTP,
			Algorithm: config.AlgoSHA1,
			Digits:    6,
			Period:    30,
			Pinned:    true,
			CreatedAt: created,
		},
		{
			Issuer:    "Cloudflare",
			Account:   "ops@example.com",
			Secret:    "GEZDGNBVGY3TQOJQ",
			Type:      config.TypeTOTP,
			Algorithm: config.AlgoSHA256,
			Digits:    8,
			Period:    30,
			Pinned:    false,
			CreatedAt: created,
		},
	}

	for _, format := range config.ExportFormats() {
		t.Run(string(format), func(t *testing.T) {
			t.Parallel()

			data, err := config.FormatBackup(entries, format)
			if err != nil {
				t.Fatalf("FormatBackup(%s) failed: %v", format, err)
			}

			// Test auto-detection.
			parsedAuto, skipped, err := config.ParseBackup(data)
			if err != nil {
				t.Fatalf("ParseBackup(%s auto) failed: %v", format, err)
			}

			if skipped != 0 || len(parsedAuto) != len(entries) {
				t.Fatalf(
					"ParseBackup(%s) got %d entries (skipped %d), want %d",
					format,
					len(parsedAuto),
					skipped,
					len(entries),
				)
			}

			// Test explicit format.
			parsedExplicit, _, err := config.ParseBackupWithFormat(data, format)
			if err != nil {
				t.Fatalf("ParseBackupWithFormat(%s) failed: %v", format, err)
			}

			for i, want := range entries {
				got := parsedExplicit[i]
				if got.Issuer != want.Issuer || got.Account != want.Account ||
					got.Secret != want.Secret {
					t.Errorf("[%s] entry %d mismatch: got %+v, want %+v", format, i, got, want)
				}

				if got.Algorithm != want.Algorithm || got.Digits != want.Digits ||
					got.Period != want.Period {
					t.Errorf(
						"[%s] entry %d params mismatch: got (%s,%d,%d), want (%s,%d,%d)",
						format,
						i,
						got.Algorithm,
						got.Digits,
						got.Period,
						want.Algorithm,
						want.Digits,
						want.Period,
					)
				}

				if (format == config.FormatFob || format == config.FormatAegis) &&
					got.Pinned != want.Pinned {
					t.Errorf(
						"[%s] entry %d pinned = %v, want %v",
						format,
						i,
						got.Pinned,
						want.Pinned,
					)
				}

				if format == config.FormatFob && !got.CreatedAt.Equal(want.CreatedAt) {
					t.Errorf(
						"[%s] entry %d created_at = %v, want %v",
						format,
						i,
						got.CreatedAt,
						want.CreatedAt,
					)
				}
			}
		})
	}
}

func TestGoogleMigrationMultiBatch(t *testing.T) {
	t.Parallel()

	entries := make([]config.NewOpts, 12)
	for i := range entries {
		entries[i] = config.NewOpts{
			Issuer:    fmt.Sprintf("Service%02d", i),
			Account:   fmt.Sprintf("user%02d@example.com", i),
			Secret:    testBackupSecret,
			Type:      config.TypeTOTP,
			Algorithm: config.AlgoSHA1,
			Digits:    6,
			Period:    30,
		}
	}

	data, err := config.FormatBackup(entries, config.FormatGoogle)
	if err != nil {
		t.Fatalf("FormatBackup(google) failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 batch URIs for 12 entries, got %d", len(lines))
	}

	parsed, skipped, err := config.ParseBackup(data)
	if err != nil {
		t.Fatalf("ParseBackup failed: %v", err)
	}

	if skipped != 0 || len(parsed) != len(entries) {
		t.Fatalf("got %d entries (skipped %d), want %d", len(parsed), skipped, len(entries))
	}

	for _, invalid := range []string{lines[0], lines[1], lines[0] + "\n" + lines[0]} {
		if _, _, err := config.ParseBackup([]byte(invalid)); err == nil {
			t.Fatal("accepted incomplete or duplicate batch")
		}
	}

	entries[0].Period = 60
	if _, err := config.FormatBackup(entries, config.FormatGoogle); err == nil {
		t.Fatal("accepted 60-second period")
	}

	// 7-digit entries are unsupported by Google Authenticator migration.
	invalid := []config.NewOpts{{
		Issuer: "Seven",
		Secret: testBackupSecret,
		Digits: 7,
		Period: 30,
	}}
	if _, err := config.FormatBackup(invalid, config.FormatGoogle); err == nil {
		t.Fatal("expected error exporting 7-digit entry in google format")
	}
}

func TestImportFormatEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("encrypted backups rejected", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name string
			json string
		}{
			{name: "aegis", json: `{"version":1,"header":{"slots":[{"type":1}]},"db":null}`},
			{
				name: "2fas",
				json: `{"schemaVersion":4,"servicesEncrypted":"ciphertext","services":[]}`,
			},
			{name: "bitwarden", json: `{"encrypted":true,"items":[]}`},
		}

		for _, tc := range cases {
			if _, _, err := config.ParseBackup([]byte(tc.json)); err == nil {
				t.Errorf("%s: expected error for encrypted backup", tc.name)
			}
		}
	})

	t.Run("bitwarden raw secret and non-totp filtering", func(t *testing.T) {
		t.Parallel()

		bw := `{
			"encrypted": false,
			"items": [
				{"type": 2, "name": "Secure Note"},
				{"type": 1, "name": "No TOTP", "login": {"username": "a"}},
				{"type": 1, "name": "Steam", "login": {"username": "b", "totp": "steam://JBSWY3DPEHPK3PXP"}},
				{"type": 1, "name": "GitLab", "login": {"username": "c@example.com", "totp": "jbsw y3dp ehpk 3pxp"}}
			]
		}`

		entries, skipped, err := config.ParseBackup([]byte(bw))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if skipped != 1 || len(entries) != 1 {
			t.Fatalf("got %d entries, skipped %d; want 1, 1", len(entries), skipped)
		}

		if entries[0].Issuer != "GitLab" || entries[0].Account != "c@example.com" {
			t.Errorf("unexpected entry: %+v", entries[0])
		}
	})

	t.Run("aegis skips non-totp entries", func(t *testing.T) {
		t.Parallel()

		aegis := `{
			"version": 1,
			"header": {"slots": null, "params": null},
			"db": {
				"version": 2,
				"entries": [
					{"type": "hotp", "name": "alice", "issuer": "HotpSvc", "info": {"secret": "JBSWY3DPEHPK3PXP", "algo": "SHA1", "digits": 6}},
					{"type": "totp", "name": "bob", "issuer": "TotpSvc", "favorite": true, "info": {"secret": "JBSWY3DPEHPK3PXP", "algo": "SHA512", "digits": 6, "period": 30}}
				]
			}
		}`

		entries, skipped, err := config.ParseBackup([]byte(aegis))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if skipped != 1 || len(entries) != 1 || !entries[0].Pinned ||
			entries[0].Algorithm != config.AlgoSHA512 {
			t.Fatalf("unexpected result: entries=%+v skipped=%d", entries, skipped)
		}
	})

	t.Run("2fas uses service name when otp issuer is empty", func(t *testing.T) {
		t.Parallel()

		twofas := `{
			"schemaVersion": 4,
			"services": [
				{"name": "Discord", "secret": "JBSWY3DPEHPK3PXP", "otp": {"account": "me@example.com", "tokenType": "TOTP"}},
				{"name": "Legacy", "secret": "JBSWY3DPEHPK3PXP", "otp": {"tokenType": "HOTP"}}
			]
		}`

		entries, skipped, err := config.ParseBackup([]byte(twofas))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if skipped != 1 || len(entries) != 1 || entries[0].Issuer != "Discord" ||
			entries[0].Account != "me@example.com" {
			t.Fatalf("unexpected result: entries=%+v skipped=%d", entries, skipped)
		}
	})
}

func TestIssuerOnlyRoundTrip(t *testing.T) {
	t.Parallel()

	entries := []config.NewOpts{
		{Issuer: testGitHubIssuer, Secret: "MZXW6YTB"},
		{Issuer: testGitHubIssuer, Account: testGitHubIssuer, Secret: testBackupSecret},
	}
	for _, format := range []config.BackupFormat{config.FormatOTPAuth, config.FormatBitwarden} {
		data, err := config.FormatBackup(entries, format)
		if err != nil {
			t.Fatal(err)
		}

		got, _, err := config.ParseBackup(data)
		if err != nil || len(got) != 2 || got[0].Label() != "GitHub" ||
			got[1].Label() != "GitHub:GitHub" {
			t.Fatalf("%s failed to preserve labels: %v", format, err)
		}
	}
}
