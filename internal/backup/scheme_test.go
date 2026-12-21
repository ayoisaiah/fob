package backup_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/backup"
	"github.com/ayoisaiah/fob/internal/vault"
)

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
