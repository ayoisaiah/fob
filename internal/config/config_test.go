package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrg/xdg"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/config"
)

func TestLoadAndEnsureConfigFile(t *testing.T) {
	dataHome := t.TempDir()
	cfgHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", cfgHome)
	xdg.Reload()
	t.Cleanup(xdg.Reload)

	if err := os.MkdirAll(filepath.Join(dataHome, "fob"), 0o700); err != nil {
		t.Fatal(err)
	}

	c, err := config.Load("")
	if err != nil {
		t.Fatalf("Load defaults: %v", err)
	}

	if c.VaultName != config.DefaultVault || c.DefaultVaultName != config.DefaultVault {
		t.Fatalf("unexpected vault names: %+v", c)
	}

	if c.Theme != config.ThemeAuto {
		t.Fatalf("unexpected theme default: %q", c.Theme)
	}

	if c.AutoLock != 5*time.Minute || c.ClipboardClear != 30*time.Second ||
		c.MinValidity != 5*time.Second {
		t.Fatalf("unexpected durations: %+v", c)
	}

	if !c.Icons || c.SearchOnStart || c.PrivacyMode {
		t.Fatalf("unexpected bool defaults: %+v", c)
	}

	if c.Defaults.Digits != 6 || c.Defaults.Period != 30 ||
		c.Defaults.Algorithm != account.AlgoSHA1 {
		t.Fatalf("unexpected entry defaults: %+v", c.Defaults)
	}

	created, err := config.EnsureConfigFile(c.Paths.Config)
	if err != nil || !created {
		t.Fatalf("EnsureConfigFile first call: created=%v err=%v", created, err)
	}

	created, err = config.EnsureConfigFile(c.Paths.Config)
	if err != nil || created {
		t.Fatalf("EnsureConfigFile second call should be no-op: created=%v err=%v", created, err)
	}

	custom := `
default_vault: work
theme: light
auto_lock: 2m
clipboard_clear: 15s
min_validity: 7s
icons: false
search_on_start: true
privacy_mode: true
defaults:
  digits: 8
  period: 60
  algorithm: SHA256
`
	if err := os.WriteFile(c.Paths.Config, []byte(custom), 0o600); err != nil {
		t.Fatal(err)
	}

	loaded, err := config.Load("")
	if err != nil {
		t.Fatalf("Load custom: %v", err)
	}

	if loaded.VaultName != "work" || loaded.DefaultVaultName != "work" ||
		loaded.Theme != config.ThemeLight ||
		loaded.AutoLock != 2*time.Minute || loaded.ClipboardClear != 15*time.Second ||
		loaded.MinValidity != 7*time.Second || loaded.Icons || !loaded.SearchOnStart ||
		!loaded.PrivacyMode || loaded.Defaults.Digits != 8 || loaded.Defaults.Period != 60 ||
		loaded.Defaults.Algorithm != account.AlgoSHA256 {
		t.Fatalf("custom config mismatch: %+v", loaded)
	}

	override, err := config.Load("personal")
	if err != nil {
		t.Fatalf("Load override: %v", err)
	}

	if override.VaultName != "personal" {
		t.Fatalf("expected vault personal, got %q", override.VaultName)
	}

	// Bad duration must fail.
	if err := os.WriteFile(c.Paths.Config, []byte("auto_lock: notaduration\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := config.Load(""); err == nil {
		t.Fatal("expected error for invalid auto_lock duration")
	}

	// Negative duration must fail.
	if err := os.WriteFile(c.Paths.Config, []byte("clipboard_clear: -5s\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := config.Load(""); err == nil {
		t.Fatal("expected error for negative clipboard_clear duration")
	}

	// Bad theme must fail.
	if err := os.WriteFile(c.Paths.Config, []byte("theme: solarized\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := config.Load(""); err == nil {
		t.Fatal("expected error for invalid theme")
	}

	// Bare 0 duration and mixed-case keys must still work.
	zeroAndCase := "Auto_Lock: 0\nClipboard_Clear: \"0\"\nDEFAULTS:\n  DIGITS: 7\n"
	if err := os.WriteFile(c.Paths.Config, []byte(zeroAndCase), 0o600); err != nil {
		t.Fatal(err)
	}

	parsed, err := config.Load("")
	if err != nil {
		t.Fatalf("Load bare 0 and mixed-case keys: %v", err)
	}

	if parsed.AutoLock != 0 || parsed.ClipboardClear != 0 || parsed.Defaults.Digits != 7 {
		t.Fatalf("unexpected parsed config: %+v", parsed)
	}
}

func TestLoadAndVaultNamesDoNotCreateDirs(t *testing.T) {
	dataHome := t.TempDir()
	cfgHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", cfgHome)
	xdg.Reload()
	t.Cleanup(xdg.Reload)

	if _, err := config.Load(""); err != nil {
		t.Fatalf("Load without dirs: %v", err)
	}

	if names, err := config.VaultNames(); err != nil || len(names) != 0 {
		t.Fatalf("VaultNames without dirs: names=%v err=%v", names, err)
	}

	for _, dir := range []string{
		filepath.Join(dataHome, config.AppName),
		filepath.Join(cfgHome, config.AppName),
	} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("expected %s not to be created, stat err=%v", dir, err)
		}
	}
}
