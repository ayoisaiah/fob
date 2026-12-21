package backup_test

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/internal/vault"

	"github.com/ayoisaiah/fob/internal/account"

	"github.com/ayoisaiah/fob/internal/backup"
)

const (
	testGitHubIssuer     = "GitHub"
	testCloudflareIssuer = "Cloudflare"
	testBackupSecret     = "JBSWY3DPEHPK3PXP"
	testSecondSecret     = "MZXW6YTB"
	testOpsAccount       = "ops"
	testWorkEmail        = "work@example.com"
	testOpsEmail         = "ops@example.com"
)

func TestParseBackupFormat(t *testing.T) {
	t.Parallel()

	cases := []struct {
		raw       string
		want      string
		allowAuto bool
		wantErr   bool
	}{
		{raw: "", allowAuto: true, want: backup.FormatAuto},
		{raw: "auto", allowAuto: true, want: backup.FormatAuto},
		{raw: "", allowAuto: false, wantErr: true},
		{raw: "auto", allowAuto: false, wantErr: true},
		{raw: "uri", allowAuto: false, want: backup.FormatOTPAuth},
		{raw: "authenticator-pro", allowAuto: false, want: backup.FormatStratum},
		{raw: "aegis", allowAuto: false, want: backup.FormatAegis},
		{raw: "twofas", allowAuto: false, want: backup.Format2FAS},
		{raw: "otpauth-migration", allowAuto: false, want: backup.FormatGoogle},
		{raw: "bitwarden", allowAuto: false, want: backup.FormatBitwarden},
		{raw: "ente", allowAuto: false, want: backup.FormatEnte},
		{raw: "ente-auth", allowAuto: false, want: backup.FormatEnte},
		{raw: "freeotp", allowAuto: false, want: backup.FormatFreeOTP},
		{raw: "freeotp+", allowAuto: false, want: backup.FormatFreeOTP},
		{raw: "andotp", allowAuto: false, want: backup.FormatAndOTP},
		{raw: "keepassxc", allowAuto: false, want: backup.FormatKeePassXC},
		{raw: "keepass", allowAuto: false, want: backup.FormatKeePassXC},
		{raw: "fob", allowAuto: false, want: backup.FormatFob},
		{raw: "unknown", allowAuto: true, wantErr: true},
	}

	for _, tc := range cases {
		gotFmt, err := backup.Lookup(tc.raw, tc.allowAuto)
		got := gotFmt.Name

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
	entries := []account.Entry{
		{
			Issuer:    testGitHubIssuer,
			Account:   testWorkEmail,
			Secret:    testBackupSecret,
			Algorithm: account.AlgoSHA1,
			Digits:    6,
			Period:    30,
			PinOrder:  1,
			CreatedAt: created,
		},
		{
			Issuer:    "Cloudflare",
			Account:   testOpsEmail,
			Secret:    "GEZDGNBVGY3TQOJQ",
			Algorithm: account.AlgoSHA256,
			Digits:    8,
			Period:    30,
			PinOrder:  0,
			CreatedAt: created,
		},
	}

	for _, formatDef := range backup.Formats() {
		format := formatDef.Name
		t.Run(format, func(t *testing.T) {
			t.Parallel()

			data, err := backup.Write(entries, format)
			if err != nil {
				t.Fatalf("FormatBackup(%s) failed: %v", format, err)
			}

			// Test auto-detection.
			parsedAuto, skipped, err := backup.Parse(
				data,
				backup.FormatAuto,
				nil,
			)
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
			parsedExplicit, _, err := backup.Parse(data, format, nil)
			if err != nil {
				t.Fatalf("ParseBackup(%s explicit) failed: %v", format, err)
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

				if (format == backup.FormatFob || format == backup.FormatAegis) &&
					got.IsPinned() != want.IsPinned() {
					t.Errorf(
						"[%s] entry %d pinned = %v, want %v",
						format,
						i,
						got.IsPinned(),
						want.IsPinned(),
					)
				}

				if format == backup.FormatFob && !got.CreatedAt.Equal(want.CreatedAt) {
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

	entries := make([]account.Entry, 12)
	for i := range entries {
		entries[i] = account.Entry{
			Issuer:    fmt.Sprintf("Service%02d", i),
			Account:   fmt.Sprintf("user%02d@example.com", i),
			Secret:    testBackupSecret,
			Algorithm: account.AlgoSHA1,
			Digits:    6,
			Period:    30,
		}
	}

	data, err := backup.Write(entries, backup.FormatGoogle)
	if err != nil {
		t.Fatalf("FormatBackup(google) failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 batch URIs for 12 entries, got %d", len(lines))
	}

	parsed, skipped, err := backup.Parse(data, backup.FormatAuto, nil)
	if err != nil {
		t.Fatalf("ParseBackup failed: %v", err)
	}

	if skipped != 0 || len(parsed) != len(entries) {
		t.Fatalf("got %d entries (skipped %d), want %d", len(parsed), skipped, len(entries))
	}

	for _, invalid := range []string{lines[0], lines[1], lines[0] + "\n" + lines[0]} {
		if _, _, err := backup.Parse([]byte(invalid), backup.FormatAuto, nil); err == nil {
			t.Fatal("accepted incomplete or duplicate batch")
		}
	}

	entries[0].Period = 60
	if _, err := backup.Write(entries, backup.FormatGoogle); err == nil {
		t.Fatal("accepted 60-second period")
	}

	// 7-digit entries are unsupported by Google Authenticator migration.
	invalid := []account.Entry{{
		Issuer: "Seven",
		Secret: testBackupSecret,
		Digits: 7,
		Period: 30,
	}}
	if _, err := backup.Write(invalid, backup.FormatGoogle); err == nil {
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
			if _, _, err := backup.Parse([]byte(tc.json), backup.FormatAuto, nil); err == nil {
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

		entries, skipped, err := backup.Parse(
			[]byte(bw),
			backup.FormatAuto,
			nil,
		)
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

	t.Run("aegis skips HOTP without a counter", func(t *testing.T) {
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

		entries, skipped, err := backup.Parse(
			[]byte(aegis),
			backup.FormatAuto,
			nil,
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if skipped != 1 || len(entries) != 1 || !entries[0].IsPinned() ||
			entries[0].Algorithm != account.AlgoSHA512 {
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

		entries, skipped, err := backup.Parse(
			[]byte(twofas),
			backup.FormatAuto,
			nil,
		)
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

	entries := []account.Entry{
		{
			Issuer:    testGitHubIssuer,
			Secret:    "MZXW6YTB",
			Algorithm: account.AlgoSHA1,
			Digits:    6,
			Period:    30,
		},
		{
			Issuer:    testGitHubIssuer,
			Account:   testGitHubIssuer,
			Secret:    testBackupSecret,
			Algorithm: account.AlgoSHA1,
			Digits:    6,
			Period:    30,
		},
	}
	for _, format := range []string{backup.FormatOTPAuth, backup.FormatBitwarden} {
		data, err := backup.Write(entries, format)
		if err != nil {
			t.Fatal(err)
		}

		got, _, err := backup.Parse(data, backup.FormatAuto, nil)
		if err != nil || len(got) != 2 || got[0].Label() != "GitHub" ||
			got[1].Label() != "GitHub:GitHub" {
			t.Fatalf("%s failed to preserve labels: %v", format, err)
		}
	}
}

func TestEncryptedAegisBackup(t *testing.T) {
	t.Parallel()

	entries := []account.Entry{
		{
			Issuer:    testGitHubIssuer,
			Account:   "user@example.com",
			Secret:    testBackupSecret,
			Algorithm: account.AlgoSHA256,
			Digits:    8,
			Period:    30,
			PinOrder:  1,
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

	data, err := backup.Encrypt(entries, backup.FormatAegis, password)
	if err != nil {
		t.Fatalf("FormatEncryptedAegisBackup failed: %v", err)
	}

	if strings.Contains(string(data), testBackupSecret) {
		t.Fatal("encrypted Aegis backup leaked plaintext secret")
	}

	for _, format := range []string{backup.FormatAuto, backup.FormatAegis} {
		got, skipped, err := backup.Parse(
			data,
			format,
			func() (string, error) { return password, nil },
		)
		if err != nil {
			t.Fatalf("ParseBackup(%s) failed: %v", format, err)
		}

		if skipped != 0 || len(got) != len(entries) {
			t.Fatalf(
				"ParseBackup(%s) got %d entries (skipped %d), want %d",
				format,
				len(got),
				skipped,
				len(entries),
			)
		}

		if got[0].Secret != testBackupSecret || !got[0].IsPinned() ||
			got[0].Algorithm != account.AlgoSHA256 ||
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

		if _, _, err := backup.Parse(data, backup.FormatAegis, func() (string, error) { return "wrong-password", nil }); err == nil {
			t.Fatal("expected error for wrong password")
		}
	})

	t.Run("empty password", func(t *testing.T) {
		t.Parallel()

		if _, err := backup.Encrypt(entries, backup.FormatAegis, ""); err == nil {
			t.Fatal("expected error for empty export password")
		}

		if _, _, err := backup.Parse(data, backup.FormatAegis, func() (string, error) { return "", nil }); err == nil {
			t.Fatal("expected error for empty import password")
		}
	})

	t.Run("no password slot", func(t *testing.T) {
		t.Parallel()

		biometricOnly := `{"version":1,"header":{"slots":[{"type":2,"uuid":"abc","key":"00","key_params":{"nonce":"00","tag":"00"}}],"params":{"nonce":"00","tag":"00"}},"db":"AAAA"}`
		if _, _, err := backup.Parse([]byte(biometricOnly), backup.FormatAegis, func() (string, error) { return password, nil }); err == nil {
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
			opts := func() (string, error) {
				prompted = true
				return "", nil // Stop before key derivation, even if validation regresses.
			}

			_, _, err := backup.Parse(data, backup.FormatAegis, opts)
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
		format  string
		wantErr string
	}{
		{backup.FormatFob, "invalid fob JSON backup"},
		{backup.FormatAuto, "invalid JSON backup"},
	} {
		_, _, err := backup.Parse(data, tc.format, nil)
		if err == nil || err.Error() != tc.wantErr {
			t.Errorf("format %s: got %v, want %q", tc.format, err, tc.wantErr)
		}
	}
}

func TestSchemeBackups(t *testing.T) {
	t.Parallel()

	data := []byte("otpauth://hotp/A:a?secret=MZXW6YTB&counter=42\n" +
		"otpauth://steam/B:b?secret=MZXW6YTB\n" +
		"otpauth://yaotp/C:c?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY&pin=0123\n" +
		"otpauth://steam/E:e?secret=MZXW6YTB&digits=6&period=45")

	entries, skipped, err := backup.Parse(data, backup.FormatOTPAuth, nil)
	if err != nil || skipped != 0 || len(entries) != 4 {
		t.Fatalf("URI import: %d skipped, %v", skipped, err)
	}

	if entries[0].Counter != 42 || entries[1].Digits != 5 || entries[2].Digits != 8 ||
		entries[3].Digits != 6 ||
		entries[3].Period != 45 {
		t.Fatal("incorrect URI defaults or overrides")
	}

	for _, tc := range []struct {
		format    string
		supported []int
	}{
		{backup.FormatFob, []int{0, 1, 2, 3}},
		{backup.FormatOTPAuth, []int{0, 1, 2, 3}},
		{backup.FormatBitwarden, []int{0, 1, 2, 3}},
		{backup.FormatAegis, []int{0, 1, 2, 3}},
		{backup.FormatStratum, []int{0, 1, 2}},
		{backup.FormatAndOTP, []int{0, 1, 3}},
		{backup.Format2FAS, []int{0, 1}},
		{backup.FormatEnte, []int{0, 1, 3}},
		{backup.FormatFreeOTP, []int{0}},
		{backup.FormatKeePassXC, []int{1, 3}},
		{backup.FormatGoogle, nil},
	} {
		t.Run(tc.format, func(t *testing.T) {
			t.Parallel()

			f, err := backup.Lookup(tc.format, false)
			if err != nil {
				t.Fatal(err)
			}

			var want []account.Entry

			for i := range entries {
				if slices.Contains(tc.supported, i) {
					want = append(want, entries[i])
					continue
				}

				if _, err := backup.Write(entries[i:i+1], tc.format); err == nil {
					t.Fatalf("lossy export succeeded at %d", i)
				}

				if f.SupportsEncryption() {
					if _, err := backup.Encrypt(entries[i:i+1], tc.format, "pass"); err == nil {
						t.Fatalf("lossy encrypted export succeeded at %d", i)
					}
				}
			}

			if len(want) == 0 {
				return
			}

			if want[0].Type == account.TypeHOTP {
				zero := want[0]
				zero.Issuer = "Zero"
				zero.Counter = 0
				want = append(want, zero)
			}

			raw, err := backup.Write(want, tc.format)
			if err != nil {
				t.Fatal(err)
			}

			got, _, err := backup.Parse(raw, tc.format, nil)
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("scheme round trip failed: %v", err)
			}

			if f.SupportsEncryption() {
				raw, err = backup.Encrypt(want, tc.format, "pass")
				if err != nil {
					t.Fatal(err)
				}

				got, _, err = backup.Parse(
					raw,
					tc.format,
					func() (string, error) { return "pass", nil },
				)
				if err != nil || !slices.Equal(got, want) {
					t.Fatalf("encrypted scheme round trip failed: %v", err)
				}
			}
		})
	}
}

func TestNativeSchemeFields(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		format  string
		raw     string
		typ     account.Type
		secret  string
		counter uint64
	}{
		{
			format: backup.FormatStratum,
			raw:    `{"Authenticators":[{"Type":1,"Counter":23,"Issuer":"A","Secret":"MZXW6YTB"}]}`,
			typ:    account.TypeHOTP, counter: 23, secret: testSecondSecret,
		},
		{
			format: backup.Format2FAS,
			raw:    `{"services":[{"name":"A","secret":"MZXW6YTB","otp":{"tokenType":"STEAM"}}]}`,
			typ:    account.TypeSteam, counter: 0, secret: testSecondSecret,
		},
	} {
		entries, _, err := backup.Parse([]byte(tc.raw), tc.format, nil)
		if err != nil || len(entries) != 1 || entries[0].Type != tc.typ ||
			entries[0].Counter != tc.counter ||
			entries[0].Secret != tc.secret {
			t.Errorf("%s native import failed: %v", tc.format, err)
		}
	}
}

func TestEncryptedPinOrder(t *testing.T) {
	t.Parallel()

	entries := []account.Entry{
		{Issuer: "A", Secret: testBackupSecret, PinOrder: 2},
		{Issuer: "B", Secret: testSecondSecret, PinOrder: 1},
	}

	data, err := backup.Encrypt(entries, backup.FormatFob, "pass")
	if err != nil {
		t.Fatal(err)
	}

	got, _, err := backup.Parse(
		data,
		backup.FormatFob,
		func() (string, error) { return "pass", nil },
	)
	if err != nil {
		t.Fatal(err)
	}

	v, err := vault.NewVault(filepath.Join(t.TempDir(), "vault.enc"), "pass")
	if err != nil {
		t.Fatal(err)
	}
	defer v.Lock()
	if _, err = v.Import(got, false); err != nil {
		t.Fatal(err)
	}

	if a, b := v.Items["A"], v.Items["B"]; a.PinOrder != 2 || b.PinOrder != 1 {
		t.Fatalf("restored positions %d, %d", a.PinOrder, b.PinOrder)
	}
}

func TestYandexExportRestrictions(t *testing.T) {
	t.Parallel()

	e := account.Entry{
		Issuer: testGitHubIssuer,
		Type:   account.TypeYandex,
		Secret: "GEZDGNBVGY3TQOJQGEZDGNBVGY",
		PIN:    "123",
	}
	e.ApplyDefaults()

	if _, err := backup.Write([]account.Entry{e}, backup.FormatAegis); err != nil {
		t.Fatal(err)
	}

	for _, size := range []int{3, 17} {
		e.PIN = strings.Repeat("1", size)
		if _, err := backup.Write([]account.Entry{e}, backup.FormatStratum); err == nil {
			t.Fatalf("accepted %d-digit PIN", size)
		}
	}

	e.PIN = "0123"

	e.Period++
	for _, format := range []string{backup.FormatAegis, backup.FormatStratum} {
		if _, err := backup.Write([]account.Entry{e}, format); err == nil {
			t.Fatalf("%s accepted custom Yandex period", format)
		}
	}
}
