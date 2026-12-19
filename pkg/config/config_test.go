//nolint:testpackage // Exercise private URI and QR parsers.
package config

import (
	"bytes"
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestParseOTPUri(t *testing.T) {
	t.Parallel()

	t.Run("valid full totp uri", func(t *testing.T) {
		t.Parallel()

		uri := "otpauth://totp/GitHub:john%40example.com?secret=JBSWY3DPEHPK3PXP&issuer=GitHub&algorithm=SHA256&digits=8&period=60"

		opts, err := parseOTPUri(uri)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if opts.Issuer != "GitHub" || opts.Account != "john@example.com" {
			t.Errorf("unexpected label: %s:%s", opts.Issuer, opts.Account)
		}

		if opts.Secret != "JBSWY3DPEHPK3PXP" {
			t.Errorf("unexpected secret: %q", opts.Secret)
		}

		if opts.Algorithm != AlgoSHA256 || opts.Digits != 8 || opts.Period != 60 ||
			opts.Type != TypeTOTP {
			t.Errorf("unexpected params: %+v", opts)
		}
	})

	t.Run("unsupported otp type rejected", func(t *testing.T) {
		t.Parallel()

		_, err := parseOTPUri("otpauth://hotp/Example:alice?secret=JBSWY3DPEHPK3PXP&counter=1")
		if err == nil {
			t.Fatal("expected error for hotp URI")
		}
	})

	t.Run("invalid scheme rejected", func(t *testing.T) {
		t.Parallel()

		_, err := parseOTPUri("https://example.com?secret=JBSWY3DPEHPK3PXP")
		if err == nil {
			t.Fatal("expected error for non-otpauth scheme")
		}
	})

	t.Run("missing secret rejected", func(t *testing.T) {
		t.Parallel()

		_, err := parseOTPUri("otpauth://totp/GitHub:work")
		if err == nil {
			t.Fatal("expected error for missing secret")
		}
	})

	t.Run("invalid digits rejected", func(t *testing.T) {
		t.Parallel()

		_, err := parseOTPUri("otpauth://totp/GitHub:work?secret=JBSWY3DPEHPK3PXP&digits=abc")
		if err == nil {
			t.Fatal("expected error for non-integer digits")
		}
	})
}

func TestDecodeQRImage(t *testing.T) {
	t.Parallel()

	uri := "otpauth://totp/Acme:alice@acme.test?secret=JBSWY3DPEHPK3PXP&issuer=Acme"
	writer := qrcode.NewQRCodeWriter()

	matrix, err := writer.Encode(uri, gozxing.BarcodeFormat_QR_CODE, 256, 256, nil)
	if err != nil {
		t.Fatalf("failed to encode QR fixture: %v", err)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, matrix); err != nil {
		t.Fatalf("failed to encode PNG: %v", err)
	}

	opts, err := decodeQRImage(buf.Bytes())
	if err != nil {
		t.Fatalf("decodeQRImage failed: %v", err)
	}

	if opts.Issuer != "Acme" || opts.Account != "alice@acme.test" ||
		opts.Secret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("unexpected decoded opts: %+v", opts)
	}

	if _, err := decodeQRImage([]byte("not-an-image")); err == nil {
		t.Fatal("expected error for invalid image bytes")
	}
}

func TestParseAlgorithmAndType(t *testing.T) {
	t.Parallel()

	if a, err := parseAlgorithm("sha-256"); err != nil || a != AlgoSHA256 {
		t.Errorf("got (%q, %v), want SHA256", a, err)
	}

	if _, err := parseAlgorithm("MD5"); err == nil {
		t.Error("expected error for MD5")
	}

	if typ, err := ParseType("TOTP"); err != nil || typ != TypeTOTP {
		t.Errorf("got (%q, %v), want totp", typ, err)
	}

	if _, err := ParseType("steam"); err == nil {
		t.Error("expected error for steam")
	}
}

func TestViperConfig(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")

	c := &Config{
		Paths: &AppPaths{
			Vault:  filepath.Join(dir, "vault.enc"),
			Config: cfgPath,
		},
		New: &NewOpts{},
	}

	if err := WithViperConfig()(c); err != nil {
		t.Fatalf("WithViperConfig default loading failed: %v", err)
	}

	if _, err := os.Stat(cfgPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("WithViperConfig should not create config.yaml on read, err=%v", err)
	}

	created, err := EnsureConfigFile(cfgPath)
	if err != nil || !created {
		t.Fatalf("EnsureConfigFile first call: created=%v err=%v", created, err)
	}

	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("expected config.yaml to exist after EnsureConfigFile: %v", err)
	}

	created, err = EnsureConfigFile(cfgPath)
	if err != nil || created {
		t.Fatalf("EnsureConfigFile second call should be a no-op: created=%v err=%v", created, err)
	}

	if c.New.Digits != 6 || c.New.Period != 30 || c.New.Algorithm != AlgoSHA1 ||
		c.New.Type != TypeTOTP {
		t.Fatalf("unexpected defaults: %+v", c.New)
	}

	if c.AutoLock != 5*time.Minute {
		t.Fatal("unexpected default timeout")
	}

	if c.ClipboardClear != 30*time.Second {
		t.Fatal("unexpected default clipboard clear delay")
	}

	if c.SmartCopy != 5*time.Second {
		t.Fatal("smart_copy should default to 5s")
	}

	if !c.Icons {
		t.Fatal("icons should default to enabled")
	}

	if c.PrivacyMode {
		t.Fatal("privacy_mode should default to disabled")
	}

	if c.DefaultVaultName != DefaultVault || c.VaultName != DefaultVault {
		t.Fatalf(
			"default_vault should default to %q, got %q/%q",
			DefaultVault,
			c.DefaultVaultName,
			c.VaultName,
		)
	}

	if err := os.WriteFile(cfgPath, []byte("default_vault: Personal\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := WithViperConfig()(c); err != nil {
		t.Fatalf("unexpected error for valid default_vault: %v", err)
	}

	if c.DefaultVaultName != "personal" || c.VaultName != "personal" ||
		filepath.Base(c.Paths.Vault) != "vault-personal.enc" {
		t.Fatalf(
			"unexpected default_vault resolution: default=%q active=%q path=%q",
			c.DefaultVaultName,
			c.VaultName,
			c.Paths.Vault,
		)
	}

	if err := WithVault(DefaultVault)(c); err != nil || c.VaultName != DefaultVault ||
		filepath.Base(c.Paths.Vault) != VaultFilename {
		t.Fatalf(
			"WithVault(default) did not reset vault path: name=%q path=%q err=%v",
			c.VaultName,
			c.Paths.Vault,
			err,
		)
	}

	if err := os.WriteFile(cfgPath, []byte("default_vault: \"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := WithViperConfig()(c); err != nil || c.DefaultVaultName != DefaultVault ||
		filepath.Base(c.Paths.Vault) != VaultFilename {
		t.Fatalf(
			"empty default_vault should fall back to default: name=%q path=%q err=%v",
			c.DefaultVaultName,
			c.Paths.Vault,
			err,
		)
	}

	if err := os.WriteFile(cfgPath, []byte("default_vault: \"bad name!\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := WithViperConfig()(c); err == nil {
		t.Fatal("expected error for invalid default_vault")
	}

	if err := os.WriteFile(cfgPath, []byte("icons: false\nprivacy_mode: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := WithViperConfig()(c); err != nil || c.Icons || !c.PrivacyMode {
		t.Fatal("could not update icons or privacy_mode")
	}

	const invalidValue = "invalid"

	for _, tc := range []struct {
		value    string
		duration time.Duration
		invalid  bool
	}{
		{"90s", 90 * time.Second, false}, {"0", 0, false}, {"-1m", 0, true}, {invalidValue, 0, true},
	} {
		if err := os.WriteFile(cfgPath, []byte("auto_lock: "+tc.value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		if err := WithViperConfig()(c); (err != nil) != tc.invalid ||
			!tc.invalid && c.AutoLock != tc.duration {
			t.Errorf("unexpected timeout result for %s", tc.value)
		}
	}

	for _, tc := range []struct {
		value    string
		duration time.Duration
		invalid  bool
	}{
		{"45s", 45 * time.Second, false}, {"0", 0, false}, {"-1s", 0, true}, {invalidValue, 0, true},
	} {
		if err := os.WriteFile(cfgPath, []byte("clipboard_clear: "+tc.value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		if err := WithViperConfig()(c); (err != nil) != tc.invalid ||
			!tc.invalid && c.ClipboardClear != tc.duration {
			t.Errorf("unexpected clipboard_clear result for %s", tc.value)
		}
	}

	for _, tc := range []struct {
		value    string
		duration time.Duration
		invalid  bool
	}{
		{"5s", 5 * time.Second, false}, {"0", 0, false}, {"-1s", 0, true}, {invalidValue, 0, true},
	} {
		if err := os.WriteFile(cfgPath, []byte("smart_copy: "+tc.value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		if err := WithViperConfig()(c); (err != nil) != tc.invalid ||
			!tc.invalid && c.SmartCopy != tc.duration {
			t.Errorf("unexpected smart_copy result for %s", tc.value)
		}
	}

	// Override with invalid digits should fail
	invalidYAML := "defaults:\n  digits: 4\n  period: 30\n  algorithm: SHA1\n  type: totp\n"
	if err := os.WriteFile(cfgPath, []byte(invalidYAML), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := WithViperConfig()(c); err == nil {
		t.Fatal("expected error for invalid defaults.digits")
	}
}

func TestUnavailableClipboard(t *testing.T) {
	t.Parallel()

	_, err := readQR(t.Context(), func() error { return errors.New("no display") })
	if !errors.Is(err, errClipboardInit) {
		t.Fatalf("expected interactive fallback sentinel, got %v", err)
	}
}

func TestInvalidImportURIs(t *testing.T) {
	t.Parallel()

	for _, suffix := range []string{"&period=0", "&digits=0", "&digits=", "&period=SECRET", "&digits=7&digits=8", "&period=%xx"} {
		_, err := parseOTPUri("otpauth://totp/demo?secret=SECRET" + suffix)
		if err == nil || strings.Contains(err.Error(), "SECRET") {
			t.Errorf("unsafe or missing error: %v", err)
		}
	}

	_, err := parseOTPUri("otpauth://totp/%zz?secret=SECRET")
	if err == nil || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("unsafe URL parse failure: %v", err)
	}
}

func TestStratumBackup(t *testing.T) {
	t.Parallel()

	data := []byte(
		`{"Authenticators":[{"Type":1},{"Type":2,"Issuer":"Acme","Username":"home","Secret":"MZXW6YTB","Algorithm":2,"Digits":8,"Period":60}]}`,
	)

	entries, skipped, err := ParseBackup(data, FormatAuto, BackupParseOpts{})
	if err != nil || len(entries) != 1 || skipped != 1 {
		t.Fatalf("parse: %v, skipped %d", err, skipped)
	}

	o := entries[0]
	if o.Label() != "Acme:home" || o.Algorithm != AlgoSHA512 || o.Digits != 8 || o.Period != 60 {
		t.Fatal("incorrect Stratum field mapping")
	}
}

func TestBackupSkipsOtherOTPTypes(t *testing.T) {
	t.Parallel()

	data := []byte(
		"otpauth://steam/one?secret=ABC\notpauth://HOTP/two?secret=ABC\notpauth://totp/three?secret=MZXW6YTB",
	)

	entries, skipped, err := ParseBackup(data, FormatAuto, BackupParseOpts{})
	if err != nil || skipped != 2 || len(entries) != 1 || entries[0].Issuer != "three" {
		t.Fatalf("mixed backup: %v, skipped %d", err, skipped)
	}

	for _, line := range []string{"otpauth:///bad", "https://example.org", "otpauth://totp/bad?period=0&secret=MZXW6YTB"} {
		if _, _, err := ParseBackup(append(data, []byte("\n"+line)...), FormatAuto, BackupParseOpts{}); err == nil {
			t.Fatal("malformed input silently skipped")
		}
	}
}
