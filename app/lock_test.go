//nolint:testpackage // Exercises private lock state.
package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/internal/account"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ayoisaiah/fob/internal/vault"
)

func TestIdleLock(t *testing.T) {
	now := time.Unix(120, 0)
	m := newTUIAt(
		[]account.Entry{{Issuer: "private issuer"}},
		func() time.Time { return now },
	)
	check := func(status string) {
		t.Helper()

		if m.screen == screenLocked ||
			!strings.Contains(ansi.Strip(m.header()), "🔓 locks in "+status) {
			t.Fatalf("missing lock status %s", status)
		}
	}
	check("5m")

	now = now.Add(time.Minute)

	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	check("4m")
	m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})

	for _, r := range "private" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	check("5m")

	now = now.Add(270 * time.Second)
	m.Update(TickMsg(now))
	check("30s")

	clip := "test"
	m.pendingClearCode = clip
	m.pendingClearAt = now.Add(30 * time.Second)
	now = now.Add(30 * time.Second)

	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen != screenLocked || len(m.rows) != 0 || len(m.accounts) != 0 ||
		m.query.Value() != "" ||
		strings.Contains(m.View().Content, "private") {
		t.Fatal("expired session still accessible")
	}

	old := writeClipboard
	defer func() { writeClipboard = old }()

	m.readClip = func() string { return clip }
	writeClipboard = func(s string) error { clip = s; return nil }

	m.Update(clearClipMsg(now))

	if clip != "" || m.screen != screenLocked {
		t.Fatal("pending clear while locked failed")
	}
}

const workVaultName = "work"

func TestManualLockAndUnlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault-work.enc")

	const (
		pass       = "test password"
		lockSecret = "MZXW6YTB"
	)
	t.Setenv("FOB_PASS", pass)

	v, err := vault.NewVault(path, pass)
	if err != nil {
		t.Fatal(err)
	}

	if err := v.Add(
		account.Entry{
			Issuer: "Example",
			Secret: lockSecret,
			Period: 30,
			Digits: 6,
		},
		false,
	); err != nil {
		t.Fatal(err)
	}

	now := time.Unix(123, 0)
	m := newTUIAt(v.List(), func() time.Time { return now })
	m.vaultName, m.vaultPath, m.unlocked, m.settings.autoLock = workVaultName, path, v, 0
	m.settings.privacy = privacyHideAll
	m.settings.smartCopy = 9 * time.Second
	m.settings.usePassword = true
	m.settings.multipleVaults = true
	m.listVaults = func() ([]string, error) { return []string{workVaultName, "other-vault"}, nil }
	m.openVaultKeychain = func(string) (*vault.Vault, error) { return nil, vault.ErrKeychainDisabled }
	press := func(s string) {
		for _, r := range s {
			m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	enter := func() { m.Update(tea.KeyPressMsg{Code: tea.KeyEnter}) }
	now = now.Add(24 * time.Hour)
	m.Update(TickMsg(now))

	if m.screen == screenLocked || strings.Contains(m.View().Content, "locks in") {
		t.Fatal("auto-lock not disabled")
	}

	press("l")

	if m.screen != screenLocked || m.unlocked != nil || len(v.Items) > 0 ||
		!strings.Contains(m.View().Content, "work") {
		t.Fatal("manual lock failed")
	}

	press("wrong")
	enter()

	if m.screen != screenLocked || m.password.Value() != "" || m.unlockError == "" {
		t.Fatal("failed unlock did not stay locked")
	}

	m.Update(tea.PasteMsg{Content: pass})

	if m.password.Value() != pass || m.unlockError != "" {
		t.Fatal("bracketed paste did not update the password after a failed unlock")
	}

	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

	if strings.Contains(m.View().Content, pass) {
		t.Fatal("password was not masked")
	}

	enter()

	if m.screen == screenLocked || m.width != 100 || m.settings.autoLock != 0 ||
		m.vaultName != workVaultName ||
		m.lastActivity != now ||
		!strings.Contains(m.View().Content, "Example") {
		t.Fatal("failed to resume selected vault")
	}

	if m.settings.privacy != privacyHideAll || m.settings.smartCopy != 9*time.Second ||
		!m.settings.usePassword ||
		!m.settings.multipleVaults ||
		m.listVaults == nil ||
		m.openVaultKeychain == nil {
		t.Fatalf(
			"session settings lost after unlock: privacy=%v smartCopy=%v usePassword=%v multi=%v listVaults=%v openKC=%v",
			m.settings.privacy,
			m.settings.smartCopy,
			m.settings.usePassword,
			m.settings.multipleVaults,
			m.listVaults != nil,
			m.openVaultKeychain != nil,
		)
	}

	press("p")

	if !m.isPinned("Example") {
		t.Fatal("pinning failed after unlock")
	}

	m.settings.autoLock = time.Minute
	now = now.Add(time.Minute)
	m.Update(TickMsg(now))

	if m.screen != screenLocked {
		t.Fatal("tick did not lock vault")
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	press(pass)
	enter()

	if m.screen != screenLocked {
		t.Fatal("missing vault unlocked")
	}
}

func TestLockStatusStability(t *testing.T) {
	t.Parallel()

	base := time.Unix(120, 900*int64(time.Millisecond))
	now := base
	m := newTUIAt(
		[]account.Entry{{Issuer: "Acme"}},
		func() time.Time { return now },
	)

	cases := []struct {
		at   time.Time
		want string
	}{
		// Stays at 5m through the first minute instead of dropping to 4m on the first tick.
		{at: time.Unix(121, 2*int64(time.Millisecond)), want: "🔓 locks in 5m"},
		{at: time.Unix(179, 1*int64(time.Millisecond)), want: "🔓 locks in 5m"},
		{at: time.Unix(181, 3*int64(time.Millisecond)), want: "🔓 locks in 4m"},
		// Transitions 1m -> 59s without jumping to 60s, and stays monotonic under tick jitter.
		{at: time.Unix(360, 998*int64(time.Millisecond)), want: "🔓 locks in 1m"},
		{at: time.Unix(362, 4*int64(time.Millisecond)), want: "🔓 locks in 59s"},
		{at: time.Unix(362, 997*int64(time.Millisecond)), want: "🔓 locks in 58s"},
		{at: time.Unix(364, 5*int64(time.Millisecond)), want: "🔓 locks in 57s"},
	}

	for _, tc := range cases {
		now = tc.at
		m.Update(TickMsg(now))

		if got := m.lockStatus(); got != tc.want {
			t.Fatalf("at %v: got %q, want %q", tc.at, got, tc.want)
		}
	}
}
