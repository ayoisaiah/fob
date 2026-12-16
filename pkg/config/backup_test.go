package config_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/pkg/config"
)

const (
	testGitHubIssuer     = "GitHub"
	testCloudflareIssuer = "Cloudflare"
	testBackupSecret     = "JBSWY3DPEHPK3PXP"
	testSecondSecret     = "MZXW6YTB"
	testOpsAccount       = "ops"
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

func TestEncryptedAegisBackup(t *testing.T) {
	t.Parallel()

	entries := []config.NewOpts{
		{
			Issuer:    testGitHubIssuer,
			Account:   "user@example.com",
			Secret:    testBackupSecret,
			Algorithm: config.AlgoSHA256,
			Digits:    8,
			Period:    30,
			Pinned:    true,
		},
		{
			Issuer:  testCloudflareIssuer,
			Account: testOpsAccount,
			Secret:  testSecondSecret,
			Digits:  6,
			Period:  60,
		},
	}

	const password = "correct-horse-battery-staple"

	data, err := config.FormatEncryptedAegisBackup(entries, password)
	if err != nil {
		t.Fatalf("FormatEncryptedAegisBackup failed: %v", err)
	}

	if strings.Contains(string(data), testBackupSecret) {
		t.Fatal("encrypted Aegis backup leaked plaintext secret")
	}

	for _, format := range []config.BackupFormat{config.FormatAuto, config.FormatAegis} {
		got, skipped, err := config.ParseBackupWithOptions(data, format, config.BackupParseOpts{
			Password: func() (string, error) { return password, nil },
		})
		if err != nil {
			t.Fatalf("ParseBackupWithOptions(%s) failed: %v", format, err)
		}

		if skipped != 0 || len(got) != len(entries) {
			t.Fatalf(
				"ParseBackupWithOptions(%s) got %d entries (skipped %d), want %d",
				format,
				len(got),
				skipped,
				len(entries),
			)
		}

		if got[0].Secret != testBackupSecret || !got[0].Pinned ||
			got[0].Algorithm != config.AlgoSHA256 ||
			got[0].Digits != 8 {
			t.Fatalf("entry 0 mismatch: %+v", got[0])
		}

		if got[1].Issuer != testCloudflareIssuer || got[1].Account != testOpsAccount ||
			got[1].Period != 60 {
			t.Fatalf("entry 1 mismatch: %+v", got[1])
		}
	}

	t.Run("wrong password", func(t *testing.T) {
		t.Parallel()

		if _, _, err := config.ParseBackupWithOptions(data, config.FormatAegis, config.BackupParseOpts{
			Password: func() (string, error) { return "wrong-password", nil },
		}); err == nil {
			t.Fatal("expected error for wrong password")
		}
	})

	t.Run("empty password", func(t *testing.T) {
		t.Parallel()

		if _, err := config.FormatEncryptedAegisBackup(entries, ""); err == nil {
			t.Fatal("expected error for empty export password")
		}

		if _, _, err := config.ParseBackupWithOptions(data, config.FormatAegis, config.BackupParseOpts{
			Password: func() (string, error) { return "", nil },
		}); err == nil {
			t.Fatal("expected error for empty import password")
		}
	})

	t.Run("no password slot", func(t *testing.T) {
		t.Parallel()

		biometricOnly := `{"version":1,"header":{"slots":[{"type":2,"uuid":"abc","key":"00","key_params":{"nonce":"00","tag":"00"}}],"params":{"nonce":"00","tag":"00"}},"db":"AAAA"}`
		if _, _, err := config.ParseBackupWithOptions([]byte(biometricOnly), config.FormatAegis, config.BackupParseOpts{
			Password: func() (string, error) { return password, nil },
		}); err == nil {
			t.Fatal("expected error for backup without password slot")
		}
	})
}

func TestAegisScryptBudget(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name                      string
		n, r, p, count, saltBytes int
		allowed                   bool
	}{
		{"single large allocation", 1 << 20, 64, 1, 1, 32, false},
		{"aggregate memory", 32768, 8, 1, 5, 32, false},
		{"aggregate work", 32768, 8, 5, 2, 32, false},
		{"many cheap slots", 2, 1, 1, 17, 32, false},
		{"oversized salt", 32768, 8, 1, 1, 33, false},
		{"memory limit", 32768, 8, 1, 4, 32, true},
		{"work limit", 32768, 8, 4, 2, 32, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			slot := fmt.Sprintf(
				`{"type":1,"key_params":{},"key":"00","salt":%q,"n":%d,"r":%d,"p":%d}`,
				strings.Repeat("00", tc.saltBytes),
				tc.n,
				tc.r,
				tc.p,
			)
			slots := strings.Repeat(slot+",", tc.count-1) + slot
			data := fmt.Appendf(
				nil,
				`{"version":1,"header":{"slots":[%s],"params":{}},"db":"AAAA"}`,
				slots,
			)

			prompted := false
			opts := config.BackupParseOpts{Password: func() (string, error) {
				prompted = true
				return "", nil // Stop before key derivation, even if validation regresses.
			}}

			_, _, err := config.ParseBackupWithOptions(data, config.FormatAegis, opts)
			if prompted != tc.allowed {
				t.Fatalf("password prompt = %v, want %v (error: %v)", prompted, tc.allowed, err)
			}

			if !tc.allowed &&
				(err == nil || !strings.Contains(err.Error(), "scrypt resource limit")) {
				t.Fatalf("expected scrypt resource limit error, got %v", err)
			}
		})
	}
}

func TestFobBackupRejectsMalformedEncryptionFlag(t *testing.T) {
	t.Parallel()

	data := []byte(
		`{"version":1,"encrypted":"true","items":[{"issuer":"GitHub","secret":"` + testBackupSecret + `"}]}`,
	)
	for _, tc := range []struct {
		format  config.BackupFormat
		wantErr string
	}{
		{config.FormatFob, "invalid fob JSON backup"},
		{config.FormatAuto, "invalid JSON backup"},
	} {
		_, _, err := config.ParseBackupWithOptions(data, tc.format, config.BackupParseOpts{})
		if err == nil || err.Error() != tc.wantErr {
			t.Errorf("format %s: got %v, want %q", tc.format, err, tc.wantErr)
		}
	}
}

func TestEncryptedFobBackup(t *testing.T) {
	t.Parallel()

	entries := []config.NewOpts{
		{
			Issuer:    testGitHubIssuer,
			Account:   "personal",
			Secret:    testBackupSecret,
			Algorithm: config.AlgoSHA256,
			Digits:    8,
			Period:    30,
			Pinned:    true,
		},
		{
			Issuer:  testCloudflareIssuer,
			Account: testOpsAccount,
			Secret:  testSecondSecret,
			Digits:  6,
			Period:  60,
		},
	}

	const password = "correct-horse-battery-staple"

	data, err := config.FormatEncryptedFobBackup(entries, password)
	if err != nil {
		t.Fatalf("FormatEncryptedFobBackup failed: %v", err)
	}

	if strings.Contains(string(data), testBackupSecret) {
		t.Fatal("encrypted fob backup leaked plaintext secret")
	}

	for _, format := range []config.BackupFormat{config.FormatAuto, config.FormatFob} {
		got, skipped, err := config.ParseBackupWithOptions(data, format, config.BackupParseOpts{
			Password: func() (string, error) { return password, nil },
		})
		if err != nil {
			t.Fatalf("ParseBackupWithOptions(%s) failed: %v", format, err)
		}

		if skipped != 0 || len(got) != len(entries) {
			t.Fatalf(
				"ParseBackupWithOptions(%s) got %d entries (skipped %d), want %d",
				format,
				len(got),
				skipped,
				len(entries),
			)
		}

		if got[0].Secret != testBackupSecret || !got[0].Pinned ||
			got[0].Algorithm != config.AlgoSHA256 ||
			got[0].Digits != 8 {
			t.Fatalf("entry 0 mismatch: %+v", got[0])
		}

		if got[1].Issuer != testCloudflareIssuer || got[1].Account != testOpsAccount ||
			got[1].Period != 60 {
			t.Fatalf("entry 1 mismatch: %+v", got[1])
		}
	}

	t.Run("wrong password", func(t *testing.T) {
		t.Parallel()

		if _, _, err := config.ParseBackupWithOptions(data, config.FormatFob, config.BackupParseOpts{
			Password: func() (string, error) { return "wrong-password", nil },
		}); err == nil {
			t.Fatal("expected error for wrong password")
		}
	})

	t.Run("empty password", func(t *testing.T) {
		t.Parallel()

		if _, err := config.FormatEncryptedFobBackup(entries, ""); err == nil {
			t.Fatal("expected error for empty export password")
		}

		if _, _, err := config.ParseBackupWithOptions(data, config.FormatFob, config.BackupParseOpts{
			Password: func() (string, error) { return "", nil },
		}); err == nil {
			t.Fatal("expected error for empty import password")
		}
	})

	t.Run("tampered ciphertext", func(t *testing.T) {
		t.Parallel()

		tampered := strings.Replace(string(data), `"ciphertext": "`, `"ciphertext": "AA`, 1)
		if _, _, err := config.ParseBackupWithOptions([]byte(tampered), config.FormatFob, config.BackupParseOpts{
			Password: func() (string, error) { return password, nil },
		}); err == nil {
			t.Fatal("expected error for tampered ciphertext")
		}
	})

	t.Run("excessive kdf memory rejected before prompt", func(t *testing.T) {
		t.Parallel()

		bad := `{"version":1,"encrypted":true,"kdf":{"name":"argon2id","salt":"AAAAAAAAAAAAAAAAAAAAAA==","time":3,"memory":99999999,"threads":4},"cipher":{"name":"aes-256-gcm","nonce":"AAAAAAAAAAAAAAAA"},"ciphertext":"AAAA"}`
		prompted := false
		_, _, err := config.ParseBackupWithOptions(
			[]byte(bad),
			config.FormatFob,
			config.BackupParseOpts{
				Password: func() (string, error) {
					prompted = true
					return password, nil
				},
			},
		)

		if prompted {
			t.Fatal("expected KDF bounds check before password prompt")
		}

		if err == nil {
			t.Fatal("expected error for excessive KDF memory")
		}
	})
}
