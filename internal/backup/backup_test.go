package backup_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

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

			if len(skipped) != 0 || len(parsedAuto) != len(entries) {
				t.Fatalf(
					"ParseBackup(%s) got %d entries (skipped %d), want %d",
					format,
					len(parsedAuto),
					len(skipped),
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

	if len(skipped) != 0 || len(parsed) != len(entries) {
		t.Fatalf("got %d entries (skipped %d), want %d", len(parsed), len(skipped), len(entries))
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

		if len(skipped) != 0 || len(entries) != 2 {
			t.Fatalf("got %d entries, skipped %d; want 2, 0", len(entries), len(skipped))
		}

		if entries[0].Issuer != "Steam" || entries[0].Type != account.TypeSteam {
			t.Errorf("unexpected steam entry: %+v", entries[0])
		}

		if entries[1].Issuer != "GitLab" || entries[1].Account != "c@example.com" {
			t.Errorf("unexpected entry: %+v", entries[1])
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

		if len(skipped) != 1 || len(entries) != 1 || !entries[0].IsPinned() ||
			entries[0].Algorithm != account.AlgoSHA512 {
			t.Fatalf("unexpected result: entries=%+v skipped=%+v", entries, skipped)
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

		if len(skipped) != 1 || len(entries) != 1 || entries[0].Issuer != "Discord" ||
			entries[0].Account != "me@example.com" {
			t.Fatalf("unexpected result: entries=%+v skipped=%+v", entries, skipped)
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

		if len(skipped) != 0 || len(got) != len(entries) {
			t.Fatalf(
				"ParseBackup(%s) got %d entries (skipped %d), want %d",
				format,
				len(got),
				len(skipped),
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

func TestPartialImportAndAllInvalid(t *testing.T) {
	t.Parallel()

	const (
		secretCanary = "CANARYSECRETBASE32"
		pinCanary    = "987654"
	)

	aegis := `{
		"version": 1,
		"header": {"slots": null, "params": null},
		"db": {
			"version": 2,
			"entries": [
				{"type": "totp", "name": "ok", "issuer": "Good", "info": {"secret": "JBSWY3DPEHPK3PXP", "algo": "SHA1", "digits": 6, "period": 30}},
				{"type": "totp", "name": "bad", "issuer": "Old VPN", "info": {"secret": "!!!` + secretCanary + `!!!", "algo": "SHA1", "digits": 6, "period": 30}},
				{"type": "totp", "name": "algo", "issuer": "BadAlgo", "info": {"secret": "JBSWY3DPEHPK3PXP", "algo": "MD5", "digits": 6, "period": 30}},
				{"type": "motp", "name": "old", "issuer": "OldType", "info": {"secret": "JBSWY3DPEHPK3PXP", "algo": "SHA1", "digits": 6, "period": 30}},
				{"type": "hotp", "name": "nocnt", "issuer": "NoCounter", "info": {"secret": "JBSWY3DPEHPK3PXP", "algo": "SHA1", "digits": 6}},
				{"type": "yandex", "name": "nopin", "issuer": "NoPIN", "info": {"secret": "GEZDGNBVGY3TQOJQGEZDGNBVGY", "algo": "SHA256", "digits": 8, "period": 30, "pin": ""}}
			]
		}
	}`

	entries, skipped, err := backup.Parse([]byte(aegis), backup.FormatAegis, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(entries) != 1 || entries[0].Issuer != "Good" {
		t.Fatalf("expected 1 valid entry (Good), got %+v", entries)
	}

	if len(skipped) != 5 {
		t.Fatalf("expected 5 skipped entries, got %d: %+v", len(skipped), skipped)
	}

	for _, s := range skipped {
		if strings.Contains(s.Name, secretCanary) || strings.Contains(s.Reason, secretCanary) ||
			strings.Contains(s.Name, pinCanary) || strings.Contains(s.Reason, pinCanary) {
			t.Fatalf("skipped entry leaked secret/PIN: %+v", s)
		}
	}

	// All-invalid backup must fail and list reasons without leaking secrets.
	allInvalid := `{
		"version": 1,
		"header": {"slots": null, "params": null},
		"db": {
			"version": 2,
			"entries": [
				{"type": "totp", "name": "bad", "issuer": "Old VPN", "info": {"secret": "!!!` + secretCanary + `!!!", "algo": "SHA1", "digits": 6, "period": 30}},
				{"type": "hotp", "name": "nocnt", "issuer": "NoCounter", "info": {"secret": "JBSWY3DPEHPK3PXP", "algo": "SHA1", "digits": 6}}
			]
		}
	}`

	_, _, err = backup.Parse([]byte(allInvalid), backup.FormatAegis, nil)
	if err == nil {
		t.Fatal("expected error when no valid entries remain")
	}

	msg := err.Error()
	if !strings.Contains(msg, "Old VPN:bad") || !strings.Contains(msg, "NoCounter:nocnt") {
		t.Fatalf("error did not list skipped entries and reasons: %s", msg)
	}

	if strings.Contains(msg, secretCanary) {
		t.Fatalf("all-invalid error leaked secret: %s", msg)
	}
}

func TestEntryNameStripsControlChars(t *testing.T) {
	t.Parallel()

	raw := `{
		"version": 1,
		"header": {"slots": null, "params": null},
		"db": {
			"version": 2,
			"entries": [
				{"type": "totp", "name": "good", "issuer": "Good", "info": {"secret": "JBSWY3DPEHPK3PXP", "algo": "SHA1", "digits": 6, "period": 30}},
				{"type": "totp", "name": "bar\r\nfake", "issuer": "Foo\u001b[31m", "info": {"secret": "!!!bad!!!", "algo": "SHA1", "digits": 6, "period": 30}},
				{"type": "totp", "name": "\u001b\r\n", "issuer": "\t\n", "info": {"secret": "!!!bad!!!", "algo": "SHA1", "digits": 6, "period": 30}}
			]
		}
	}`

	_, skipped, err := backup.Parse([]byte(raw), backup.FormatAegis, nil)
	if err != nil {
		t.Fatalf("backup.Parse: %v", err)
	}

	if len(skipped) != 2 {
		t.Fatalf("got %d skipped entries, want 2: %+v", len(skipped), skipped)
	}

	if skipped[0].Name != "Foo[31m:barfake" {
		t.Errorf("skipped[0].Name = %q, want %q", skipped[0].Name, "Foo[31m:barfake")
	}

	if skipped[1].Name != "entry 3" {
		t.Errorf("skipped[1].Name = %q, want %q", skipped[1].Name, "entry 3")
	}
}

func TestParseWrongTextFileOmitsLines(t *testing.T) {
	t.Parallel()

	raw := "not a backup\njust some text\nanother line\n"

	_, _, err := backup.Parse([]byte(raw), backup.FormatAuto, nil)
	if err == nil {
		t.Fatal("expected error for plain text file")
	}

	if got, want := err.Error(), "no valid OTP accounts found in backup"; got != want {
		t.Fatalf("err = %q, want %q", got, want)
	}
}
