//nolint:testpackage // Exercise private TUI model state.
package app

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otp"
)

func TestMaskedCode(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		want   string
		digits int
	}{
		{digits: 6, want: "••• •••"},
		{digits: 7, want: "•••••••"},
		{digits: 8, want: "•••• ••••"},
		{digits: 0, want: "••• •••"},
	} {
		if got := maskedCode(tc.digits); got != tc.want {
			t.Errorf("maskedCode(%d) = %q, want %q", tc.digits, got, tc.want)
		}
	}
}

const (
	testTUIPrivacyIssuer  = "acme"
	testTUIPrivacyAccount = "admin"
	testTUIPrivacySecret  = "KRSXG5CTMVRXEZLU"
)

func TestTUIPrivacyMode(t *testing.T) {
	items := []account.Entry{
		testTOTPEntry(testTUIPrivacyIssuer, testTUIPrivacyAccount, testCopySecret),
		{
			Issuer:    testGitHubIssuer,
			Account:   testWorkAccount,
			Secret:    testTUIPrivacySecret,
			Digits:    8,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
	}

	fixedNow := time.Unix(6, 0) // 24s remaining
	m := newTUIAt(items, func() time.Time { return fixedNow })
	m.width, m.height = 120, 40
	m.settings.privacy = privacyOff

	awsCode := m.formatted(&items[0], fixedNow, false)
	awsNext := m.formatted(&items[0], fixedNow, true)
	ghCode := m.formatted(&items[1], fixedNow, false)
	ghNext := m.formatted(&items[1], fixedNow, true)

	// Default (off): all codes visible.
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, awsCode) || !strings.Contains(view, ghCode) {
		t.Fatal("expected all codes visible when privacy is off")
	}

	// Cycle: off -> selected only.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	if m.settings.privacy != privacySelectedOnly ||
		!strings.Contains(m.toast, "selected account only") {
		t.Fatalf("expected privacySelectedOnly, got mode=%v toast=%q", m.settings.privacy, m.toast)
	}

	if got, want := m.notice(), m.theme.body.Render(m.toast); got != want {
		t.Fatalf("expected neutral privacy notice %q, got %q", want, got)
	}

	view = ansi.Strip(m.View().Content)
	if !strings.Contains(view, awsCode) || !strings.Contains(view, awsNext) {
		t.Fatal("expected selected account codes visible in selected-only mode")
	}

	if strings.Contains(view, ghCode) || strings.Contains(view, ghNext) {
		t.Fatal("expected unselected account codes masked in selected-only mode")
	}

	if !strings.Contains(view, "•••• ••••") {
		t.Fatal("expected 8-digit masked placeholder for unselected account")
	}

	// Moving cursor reveals the newly selected account and masks the previous one.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})

	view = ansi.Strip(m.View().Content)
	if !strings.Contains(view, ghCode) || !strings.Contains(view, ghNext) {
		t.Fatal("expected newly selected account codes visible")
	}

	if strings.Contains(view, awsCode) || strings.Contains(view, awsNext) {
		t.Fatal("expected previously selected account codes masked after move")
	}

	// Cycle: selected only -> hide all.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	if m.settings.privacy != privacyHideAll || !strings.Contains(m.toast, "all codes hidden") {
		t.Fatalf("expected privacyHideAll, got mode=%v toast=%q", m.settings.privacy, m.toast)
	}

	view = ansi.Strip(m.View().Content)
	for _, code := range []string{awsCode, awsNext, ghCode, ghNext} {
		if strings.Contains(view, code) {
			t.Fatalf("expected code %q hidden in hide-all mode", code)
		}
	}

	if !strings.Contains(view, "next •••• ••••") {
		t.Fatal("expected detail next code masked in hide-all mode")
	}

	// Copy still works in hide-all mode.
	origClip := writeClipboard
	defer func() { writeClipboard = origClip }()

	var copied string

	writeClipboard = func(text string) error {
		copied = text
		return nil
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	want, err := otp.GenerateTOTPAt(items[1].Secret, 30, 8, items[1].Algorithm.HashFunc(), fixedNow)
	if err != nil || copied != want {
		t.Fatalf("copy in hide-all mode got %q, want %q (err=%v)", copied, want, err)
	}

	// Cycle: hide all -> off.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	if m.settings.privacy != privacyOff || !strings.Contains(m.toast, "all codes visible") {
		t.Fatalf("expected privacyOff, got mode=%v toast=%q", m.settings.privacy, m.toast)
	}
}
