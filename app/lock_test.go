//nolint:testpackage // Exercises private lock state.
package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
)

func TestIdleLock(t *testing.T) {
	now := time.Unix(120, 0)
	m := newTUIAt(
		[]vault.Item{{Issuer: "private issuer"}},
		func() time.Time { return now },
	)
	check := func(status string) {
		t.Helper()

		if m.locked ||
			!strings.Contains(ansi.Strip(m.header()), "🔓 locks in "+status) {
			t.Fatalf("missing lock status %s", status)
		}
	}
	check("5m")

	now = now.Add(time.Minute)

	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	check("4m")
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("private")})
	check("5m")

	now = now.Add(270 * time.Second)
	m.Update(TickMsg(now))
	check("30s")

	now = now.Add(30 * time.Second)

	m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if !m.locked || len(m.rows) != 0 || len(m.accounts) != 0 ||
		m.query.Value() != "" ||
		strings.Contains(m.View(), "private") {
		t.Fatal("expired session still accessible")
	}

	old := writeClipboard
	defer func() { writeClipboard = old }()

	clip := "test"
	m.readClip = func() string { return clip }
	writeClipboard = func(s string) error { clip = s; return nil }

	m.Update(clearClipMsg{clip})

	if clip != "" || !m.locked {
		t.Fatal("pending clear while locked failed")
	}
}

func TestManualLockAndUnlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault-work.enc")

	const (
		pass          = "test password"
		lockSecret    = "MZXW6YTB"
		workVaultName = "work"
	)
	t.Setenv("FOB_PASS", pass)

	v, err := vault.NewVault(path, pass)
	if err != nil {
		t.Fatal(err)
	}

	if err := v.Add(
		&config.NewOpts{
			Issuer: "Example",
			Secret: lockSecret,
			Period: 30,
			Digits: 6,
		},
	); err != nil {
		t.Fatal(err)
	}

	now := time.Unix(123, 0)
	m := newTUIAt(v.List(), func() time.Time { return now })
	m.vaultName, m.vaultPath, m.unlocked, m.autoLock = workVaultName, path, v, 0
	press := func(s string) { m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}) }
	enter := func() { m.Update(tea.KeyMsg{Type: tea.KeyEnter}) }
	now = now.Add(24 * time.Hour)
	m.Update(TickMsg(now))

	if m.locked || strings.Contains(m.View(), "locks in") {
		t.Fatal("auto-lock not disabled")
	}

	press("l")

	if !m.locked || m.unlocked != nil || len(v.Items) > 0 ||
		!strings.Contains(m.View(), "work") {
		t.Fatal("manual lock failed")
	}

	press("wrong")
	enter()

	if !m.locked || m.password.Value() != "" || m.unlockError == "" {
		t.Fatal("failed unlock did not stay locked")
	}

	press(pass)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

	if strings.Contains(m.View(), pass) {
		t.Fatal("password was not masked")
	}

	enter()

	if m.locked || m.width != 100 || m.autoLock != 0 || m.vaultName != "work" ||
		m.lastActivity != now ||
		!strings.Contains(m.View(), "Example") {
		t.Fatal("failed to resume selected vault")
	}

	press("p")

	if !m.pinned["Example"] {
		t.Fatal("pinning failed after unlock")
	}

	m.autoLock = time.Minute
	now = now.Add(time.Minute)
	m.Update(TickMsg(now))

	if !m.locked {
		t.Fatal("tick did not lock vault")
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	press(pass)
	enter()

	if !m.locked {
		t.Fatal("missing vault unlocked")
	}
}
