//nolint:testpackage // Tests exercise unexported TUI state and selectedVaultName helper.
package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/internal/account"

	tea "charm.land/bubbletea/v2"
	"github.com/adrg/xdg"
	"github.com/charmbracelet/x/ansi"
	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/vault"
)

const officeVault = "office"

func createTestVault(t *testing.T, dir, name, password, issuer string) (string, *vault.Vault) {
	t.Helper()

	path := config.VaultPath(dir, name)

	v, err := vault.NewVault(path, password)
	if err != nil {
		t.Fatalf("create vault %s: %v", name, err)
	}

	if err := v.Add(account.Entry{
		Issuer:    issuer,
		Account:   name + "@example.com",
		Secret:    "JBSWY3DPEHPK3PXP",
		Algorithm: account.AlgoSHA1,
		Digits:    6,
		Period:    30,
	}, false); err != nil {
		t.Fatalf("add item to vault %s: %v", name, err)
	}

	return path, v
}

func TestVaultPrecedence(t *testing.T) {
	xdgConfig := t.TempDir()
	xdgData := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdgConfig)
	t.Setenv("XDG_DATA_HOME", xdgData)
	xdg.Reload()
	t.Cleanup(xdg.Reload)

	cfgDir := filepath.Join(xdgConfig, config.AppName)
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(cfgDir, config.ConfigFilename), []byte("default_vault: personal\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) string {
		t.Helper()

		var got string

		cmd := &cli.Command{
			Name: config.AppName,
			Flags: []cli.Flag{
				&cli.StringFlag{Name: "vault", Value: config.DefaultVault},
			},
			Action: func(_ context.Context, c *cli.Command) error {
				cfg, err := config.Load(selectedVaultName(c))
				if err != nil {
					return err
				}

				got = cfg.VaultName

				return nil
			},
		}
		if err := cmd.Run(t.Context(), append([]string{config.AppName}, args...)); err != nil {
			t.Fatalf("run %v: %v", args, err)
		}

		return got
	}

	// Config file default_vault applies when neither env nor flag is set.
	t.Setenv("FOB_VAULT", "")

	if got := run(); got != "personal" {
		t.Fatalf("got %q, want personal from config", got)
	}

	// FOB_VAULT overrides config file default_vault.
	t.Setenv("FOB_VAULT", officeVault)

	if got := run(); got != officeVault {
		t.Fatalf("got %q, want %s from FOB_VAULT", got, officeVault)
	}

	// Explicit --vault flag overrides both FOB_VAULT and config file.
	if got := run("--vault", "default"); got != "default" {
		t.Fatalf("got %q, want default from --vault", got)
	}
}

func TestVaultSwitcherKeychainAndPassword(t *testing.T) {
	dir := t.TempDir()
	defaultPath, defaultVault := createTestVault(
		t,
		dir,
		config.DefaultVault,
		"pass-default",
		"PersonalApp",
	)
	workPath, _ := createTestVault(t, dir, officeVault, "pass-office", "OfficeApp")
	teamPath, _ := createTestVault(t, dir, "team", "pass-team", "TeamApp")

	t.Setenv("FOB_PASS", "")

	fixedNow := time.Unix(6, 0)
	m := newTUIAt(defaultVault.List(), func() time.Time { return fixedNow })
	m.width, m.height = 100, 30
	m.unlocked = defaultVault
	m.vaultName = config.DefaultVault
	m.vaultPath = defaultPath
	m.settings.privacy = privacySelectedOnly
	m.settings.multipleVaults = true
	m.listVaults = func() ([]string, error) {
		return []string{config.DefaultVault, officeVault, "team"}, nil
	}
	m.openVaultKeychain = func(path string) (*vault.Vault, error) {
		if path == workPath {
			return vault.OpenExisting(workPath, "pass-office")
		}

		return nil, vault.ErrUnlockFailed
	}

	// Open switcher with 'v'.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
	if m.screen != screenSwitcher || m.switcher == nil {
		t.Fatal("expected vault switcher to open on v")
	}

	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "Switch Vault") || !strings.Contains(view, "(current)") {
		t.Fatalf("unexpected switcher view:\n%s", view)
	}

	// Selecting the current vault closes the switcher without locking.
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen == screenSwitcher || m.vaultName != config.DefaultVault {
		t.Fatalf(
			"expected switcher to close on current vault, switching=%v vault=%q",
			m.screen == screenSwitcher,
			m.vaultName,
		)
	}

	// Switch to 'office' via keychain.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
	_, _ = m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"}) // office
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen == screenSwitcher || m.vaultName != officeVault || m.vaultPath != workPath {
		t.Fatalf(
			"expected switch to office, switching=%v vault=%q path=%q",
			m.screen == screenSwitcher,
			m.vaultName,
			m.vaultPath,
		)
	}

	if len(m.accounts) != 1 || m.accounts[0].Issuer != "OfficeApp" {
		t.Fatalf("expected OfficeApp accounts, got %+v", m.accounts)
	}

	if m.settings.privacy != privacySelectedOnly {
		t.Fatalf("expected privacy mode preserved across switch, got %v", m.settings.privacy)
	}

	if !strings.Contains(m.toast, "Switched to office") {
		t.Fatalf("expected switched toast, got %q", m.toast)
	}

	// Switch to 'team' which is not in keychain -> password prompt.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
	_, _ = m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"}) // team
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen != screenSwitcher || m.switcher == nil || !m.switcher.needsPassword {
		t.Fatal("expected password prompt for team vault")
	}

	if m.vaultName != officeVault {
		t.Fatalf("current vault should remain office while prompting, got %q", m.vaultName)
	}

	// Wrong password keeps prompt open with an error.
	for _, r := range "wrong" {
		_, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != screenSwitcher || m.switcher == nil || !m.switcher.needsPassword ||
		m.switcher.err == "" {
		t.Fatalf("expected auth error on wrong password, err=%q", m.switcher.err)
	}

	// Esc backs out of password prompt to vault list without losing active vault.
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.screen != screenSwitcher || m.switcher.needsPassword || m.vaultName != officeVault {
		t.Fatal("expected esc to return to switcher list")
	}

	// Enter again and unlock with correct password.
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	for _, r := range "pass-team" {
		_, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen == screenSwitcher || m.vaultName != "team" || m.vaultPath != teamPath {
		t.Fatalf(
			"expected switch to team, switching=%v vault=%q path=%q",
			m.screen == screenSwitcher,
			m.vaultName,
			m.vaultPath,
		)
	}

	if len(m.accounts) != 1 || m.accounts[0].Issuer != "TeamApp" {
		t.Fatalf("expected TeamApp accounts, got %+v", m.accounts)
	}
}

func TestVaultSwitcherListErrorAndEnvPass(t *testing.T) {
	dir := t.TempDir()
	defaultPath, defaultVault := createTestVault(t, dir, config.DefaultVault, "same-pass", "One")
	_, _ = createTestVault(t, dir, "second", "same-pass", "Two")

	m := newTUIAt(defaultVault.List(), time.Now)
	m.width, m.height = 100, 30
	m.unlocked = defaultVault
	m.vaultName = config.DefaultVault
	m.vaultPath = defaultPath
	m.settings.multipleVaults = true
	m.listVaults = func() ([]string, error) {
		return nil, errors.New("boom")
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
	if m.screen == screenSwitcher || !strings.Contains(m.toast, "Could not list vaults") {
		t.Fatalf(
			"expected list error toast, switching=%v toast=%q",
			m.screen == screenSwitcher,
			m.toast,
		)
	}

	// FOB_PASS matching target vault unlocks immediately.
	t.Setenv("FOB_PASS", "same-pass")

	m.listVaults = func() ([]string, error) {
		return []string{config.DefaultVault, "second"}, nil
	}
	m.openVaultKeychain = func(string) (*vault.Vault, error) {
		return nil, errors.New("keychain should not be called when FOB_PASS matches")
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
	_, _ = m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen == screenSwitcher || m.vaultName != "second" || len(m.accounts) != 1 ||
		m.accounts[0].Issuer != "Two" {
		t.Fatalf(
			"expected FOB_PASS switch to second, switching=%v vault=%q accounts=%+v",
			m.screen == screenSwitcher,
			m.vaultName,
			m.accounts,
		)
	}

	// Mismatched FOB_PASS falls back to keychain/password prompt without showing an error first.
	t.Setenv("FOB_PASS", "wrong-for-default")

	m.openVaultKeychain = func(string) (*vault.Vault, error) {
		return nil, vault.ErrUnlockFailed
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
	_, _ = m.Update(tea.KeyPressMsg{Code: 'k', Text: "k"})
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen != screenSwitcher || m.switcher == nil || !m.switcher.needsPassword {
		t.Fatal("expected password prompt when FOB_PASS does not match target vault")
	}

	if m.switcher.err != "" {
		t.Fatalf("expected empty error before user enters password, got %q", m.switcher.err)
	}

	// --password forces a password prompt even when FOB_PASS matches the target vault.
	t.Setenv("FOB_PASS", "same-pass")

	m.settings.usePassword = true
	m.screen = screenList
	m.switcher = nil

	_, _ = m.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
	_, _ = m.Update(tea.KeyPressMsg{Code: 'k', Text: "k"})
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen != screenSwitcher || m.switcher == nil || !m.switcher.needsPassword {
		t.Fatal("expected password prompt when --password is set even if FOB_PASS matches")
	}
}

func TestVaultSwitcherDisabledWithSingleVault(t *testing.T) {
	m := newTUIAt(nil, time.Now)
	m.width, m.height = 120, 40
	m.settings.multipleVaults = false

	footer := ansi.Strip(m.footer())
	if strings.Contains(footer, "v vaults") {
		t.Fatalf("expected v vaults hidden with single vault, got %q", footer)
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
	if m.screen == screenSwitcher || m.switcher != nil || m.toast != "" {
		t.Fatalf(
			"expected v to be a no-op with single vault, switching=%v toast=%q",
			m.screen == screenSwitcher,
			m.toast,
		)
	}

	m.settings.multipleVaults = true

	footer = ansi.Strip(m.footer())
	if !strings.Contains(footer, "v vaults") {
		t.Fatalf("expected v vaults shown with multiple vaults, got %q", footer)
	}
}

func TestVaultSwitchPreservesHooksAndRejectsStaleCopyTick(t *testing.T) {
	dir := t.TempDir()
	pathA, vaultA := createTestVault(t, dir, "vault-a", "pass-a", "SharedLabel")
	pathB, vaultB := createTestVault(t, dir, "vault-b", "pass-b", "SharedLabel")

	// Also add the exact same label under vaultB with a different secret so a stale tick would match by label.
	if err := vaultB.Add(account.Entry{
		Issuer:    "SharedLabel",
		Account:   "vault-a@example.com",
		Secret:    "MFRGGZDFMZTWQ2LK",
		Algorithm: account.AlgoSHA1,
		Digits:    6,
		Period:    30,
	}, false); err != nil {
		t.Fatal(err)
	}

	var enrollCalled, clipCalled, listCalled, keychainCalled bool

	fixedNow := time.Unix(28, 0)
	m := newTUIAt(vaultA.List(), func() time.Time { return fixedNow })
	m.unlocked = vaultA
	m.vaultName = "vault-a"
	m.vaultPath = pathA
	m.settings.smartCopy = 5 * time.Second
	m.readClip = func() string { clipCalled = true; return "" }
	m.readEnrollClip = func() (*account.Entry, error) { enrollCalled = true; return nil, errors.New("empty") }
	m.listVaults = func() ([]string, error) { listCalled = true; return []string{"vault-a", "vault-b"}, nil }
	m.openVaultKeychain = func(string) (*vault.Vault, error) { keychainCalled = true; return nil, vault.ErrUnlockFailed }

	const sharedLabel = "SharedLabel:vault-a@example.com"

	// Seed QR state before switching.
	m.qr = &qrState{label: sharedLabel}

	// Start a smart-copy tick in vault A.
	staleGen := m.copyGen

	cmd := m.copyItem(&m.accounts[0], false, true)
	if cmd == nil {
		t.Fatal("expected smart-copy tick cmd")
	}

	// Switch to vault B.
	m.applySwitchedVault("vault-b", pathB, vaultB)

	if m.readClip == nil || m.readEnrollClip == nil || m.listVaults == nil ||
		m.openVaultKeychain == nil {
		t.Fatal("expected vault switch to preserve all hooks")
	}

	_ = m.readClip()
	_, _ = m.readEnrollClip()
	_, _ = m.listVaults()
	_, _ = m.openVaultKeychain(pathB)

	if !clipCalled || !enrollCalled || !listCalled || !keychainCalled {
		t.Fatalf(
			"expected preserved hooks called: clip=%v enroll=%v list=%v keychain=%v",
			clipCalled,
			enrollCalled,
			listCalled,
			keychainCalled,
		)
	}

	if m.qr != nil {
		t.Fatalf("expected qr cleared after switch, qr=%v", m.qr)
	}

	// Delivering the stale pendingCopyMsg from vault A must be dropped even though the label exists in vault B.
	_, copyCmd := m.Update(pendingCopyMsg{
		label: sharedLabel,
		gen:   staleGen,
		quit:  true,
	})
	if copyCmd != nil || m.copied != nil {
		t.Fatalf("expected stale pendingCopyMsg dropped, cmd=%v copied=%+v", copyCmd, m.copied)
	}
}
