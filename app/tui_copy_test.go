//nolint:testpackage // Exercise private model state and the clipboard hook.
package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
)

func TestScrollAndCopyFailure(t *testing.T) {
	items := make([]account.Entry, 22)
	for i := range items {
		items[i] = account.Entry{
			Issuer: fmt.Sprintf("item%02d", i),
			Secret: testTUISecret,
			Digits: 6,
			Period: 30,
		}
	}

	m := newTUIAt(items, func() time.Time { return time.Unix(0, 0) })

	m.height = 15
	for range 21 {
		_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}

	if view := m.View().Content; !strings.Contains(view, "item21") ||
		strings.Contains(view, "item00") ||
		strings.Count(view, "\n") >= m.height {
		t.Fatal("unexpected viewport")
	}

	orig := writeClipboard
	defer func() { writeClipboard = orig }()

	writeClipboard = func(string) error { return errClipboardWrite }
	m.toast = "previous success"

	updated, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !strings.Contains(updated.View().Content, "clipboard unavailable") {
		t.Fatal("copy failure hidden")
	}
}

func TestClipboard(t *testing.T) {
	old := writeClipboard
	defer func() { writeClipboard = old }()

	it := account.Entry{Issuer: "example", Period: 60, Digits: 8, Secret: testTUISecret}
	now := time.Unix(25, 0)
	m := newTUIAt([]account.Entry{it}, func() time.Time { return now })

	var clip string

	writeClipboard = func(value string) error { clip = value; return nil }
	m.readClip = func() string { return clip }
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})

	want, err := otp.GenerateTOTPAt(it.Secret, 60, 8, it.Algorithm.HashFunc(), time.Unix(60, 0))
	if cmd == nil || err != nil || clip != want {
		t.Fatal("incorrect next copy")
	}

	first := m.pendingClearAt
	now = now.Add(time.Second)

	m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	m.Update(clearClipMsg(first))

	if clip != want {
		t.Fatal("earlier timer cleared a repeated copy")
	}

	m.Update(clearClipMsg(m.pendingClearAt))

	if clip != "" {
		t.Fatal("code left on clipboard")
	}

	m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})

	clip = "other"

	m.Update(clearClipMsg(m.pendingClearAt))

	if clip != "other" {
		t.Fatal("overwrote newer clipboard contents")
	}

	m.settings.clipboardClear = 0
	_, cmd = m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})

	if cmd != nil || !strings.HasPrefix(m.toast, "✓ Copied example · valid in ") {
		t.Fatalf(
			"expected disabled clipboard clear with valid-in toast, got cmd=%v toast=%q",
			cmd,
			m.toast,
		)
	}
}

func TestTUICopyAndQuit(t *testing.T) {
	items := []account.Entry{
		testTOTPEntry(testGitHubIssuer, testWorkAccount, testCopySecret),
	}

	origClip := writeClipboard
	defer func() { writeClipboard = origClip }()

	var copied string

	writeClipboard = func(text string) error {
		copied = text
		return nil
	}

	fixedNow := time.Unix(10, 0)
	m := newTUIAt(items, func() time.Time { return fixedNow })

	_, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if cmd == nil {
		t.Fatal("expected quit command after pressing y")
	}

	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg, got %T", cmd())
	}

	want, err := otp.GenerateTOTPAt(items[0].Secret, 30, 6, items[0].Algorithm.HashFunc(), fixedNow)
	if err != nil || copied != want {
		t.Fatalf("copied %q, want %q (err=%v)", copied, want, err)
	}

	// Clipboard failure must NOT quit.
	writeClipboard = func(string) error { return errClipboardWrite }

	_, cmd = m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if cmd != nil {
		t.Fatal("expected nil cmd when clipboard fails on copy-and-quit")
	}

	if !strings.Contains(m.toast, "clipboard unavailable") {
		t.Fatalf("expected clipboard error toast, got %q", m.toast)
	}
}

func TestTUISmartCopy(t *testing.T) {
	items := []account.Entry{
		testTOTPEntry(testGitHubIssuer, testWorkAccount, testCopySecret),
	}

	origClip := writeClipboard
	defer func() { writeClipboard = origClip }()

	var copied string

	writeClipboard = func(text string) error {
		copied = text
		return nil
	}

	now := time.Unix(27, 0) // 3s remaining
	m := newTUIAt(items, func() time.Time { return now })
	m.settings.smartCopy = 31 * time.Second
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if copied != "" || !strings.Contains(m.toast, "exceeds account period") {
		t.Fatal("expected invalid minimum to prevent copy")
	}

	m.settings.smartCopy = 5 * time.Second

	// Pressing enter with < 5s remaining waits instead of copying immediately.
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || copied != "" || !strings.Contains(m.toast, "Waiting 3s") {
		t.Fatalf("expected waiting state, copied=%q toast=%q cmd=%v", copied, m.toast, cmd)
	}

	if got, want := m.notice(), m.theme.body.Render(m.toast); got != want {
		t.Fatalf("expected neutral waiting notice %q, got %q", want, got)
	}

	if !strings.HasPrefix(m.toast, "◉ ") {
		t.Fatalf("expected waiting toast to start with status dot, got %q", m.toast)
	}

	// Waiting toast counts down on subsequent ticks.
	now = time.Unix(28, 0)
	_, _ = m.Update(TickMsg(now))

	if !strings.Contains(m.toast, "Waiting 2s") {
		t.Fatalf("expected countdown to 2s, got toast=%q", m.toast)
	}

	now = time.Unix(29, 0)
	_, _ = m.Update(TickMsg(now))

	if !strings.Contains(m.toast, "Waiting 1s") {
		t.Fatalf("expected countdown to 1s, got toast=%q", m.toast)
	}

	// Pressing 'n' (next) copies immediately without waiting and cancels the earlier wait.
	staleGen := m.copyGen
	_, _ = m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})

	wantNext, err := otp.GenerateTOTPAt(
		items[0].Secret,
		30,
		6,
		items[0].Algorithm.HashFunc(),
		now.Add(30*time.Second),
	)
	if err != nil || copied != wantNext {
		t.Fatalf("next copy got %q, want %q (err=%v)", copied, wantNext, err)
	}

	// Stale pending copy from before 'n' is ignored.
	copied = ""
	now = time.Unix(30, 0)

	_, cmd = m.Update(pendingCopyMsg{label: testGitHubWork, gen: staleGen, quit: true})
	if copied != "" || cmd != nil {
		t.Fatalf("expected stale pending copy to be ignored, copied=%q cmd=%v", copied, cmd)
	}

	// Switching to a new waiting copy cancels the previous one; the latest fires.
	now = time.Unix(27, 0)
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	firstGen := m.copyGen
	_, _ = m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	latestGen := m.copyGen

	if firstGen == latestGen {
		t.Fatal("expected second waiting copy to increment copyGen")
	}

	now = time.Unix(30, 0)

	_, cmd = m.Update(pendingCopyMsg{label: testGitHubWork, gen: firstGen, quit: false})
	if copied != "" || cmd != nil {
		t.Fatalf("expected superseded pending copy to be ignored, copied=%q cmd=%v", copied, cmd)
	}

	_, cmd = m.Update(pendingCopyMsg{label: testGitHubWork, gen: latestGen, quit: true})

	if copied != wantNext {
		t.Fatalf("pending copy got %q, want %q", copied, wantNext)
	}

	if cmd == nil {
		t.Fatal("expected quit command after pending copy-and-quit")
	}

	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg, got %T", cmd())
	}

	// Pending copy is ignored when locked.
	copied = ""
	m.screen = screenLocked
	_, cmd = m.Update(pendingCopyMsg{label: testGitHubWork, gen: m.copyGen, quit: true})

	if copied != "" || cmd != nil {
		t.Fatalf("expected locked pending copy to be ignored, copied=%q cmd=%v", copied, cmd)
	}
}

func TestCopyFeedbackAndHeaderNotice(t *testing.T) {
	origClip := writeClipboard
	defer func() { writeClipboard = origClip }()

	writeClipboard = func(string) error { return nil }

	fixedNow := time.Unix(6, 0) // 24s remaining in 30s window
	items := []account.Entry{
		{
			Issuer:    testGitHubName,
			Account:   "ci",
			Secret:    testTUISecret,
			Algorithm: account.AlgoSHA1,
			Digits:    6,
			Period:    30,
			PinOrder:  1,
		},
	}

	m := newTUIAt(items, func() time.Time { return fixedNow })
	m.width, m.height = 120, 40

	// Current code copy shows issuer:account and remaining validity.
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	wantCurrent := "✓ Copied GitHub:ci · valid for 24s"
	if m.toast != wantCurrent {
		t.Fatalf("got toast %q, want %q", m.toast, wantCurrent)
	}

	// Notification appears in the header beside "pinned", not in the sidebar.
	header := ansi.Strip(m.header())
	foundBesidePinned := false

	for line := range strings.SplitSeq(header, "\n") {
		if strings.Contains(line, "pinned") && strings.Contains(line, wantCurrent) {
			foundBesidePinned = true
			break
		}
	}

	if !foundBesidePinned {
		t.Fatalf("expected toast beside pinned in header, got:\n%s", header)
	}

	if detail := ansi.Strip(m.detail(30)); strings.Contains(detail, wantCurrent) {
		t.Fatalf("expected toast removed from sidebar, got:\n%s", detail)
	}

	// Next code copy shows "valid in".
	_, _ = m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})

	wantNext := "✓ Copied GitHub:ci · valid in 24s"
	if m.toast != wantNext {
		t.Fatalf("got toast %q, want %q", m.toast, wantNext)
	}

	// Narrower 80x24 header also places notification beside pinned (truncated if long).
	m.width, m.height = 80, 24
	header = ansi.Strip(m.header())
	foundBesidePinned = false

	for line := range strings.SplitSeq(header, "\n") {
		if strings.Contains(line, "pinned") && strings.Contains(line, "✓ Copied GitHub:ci") {
			foundBesidePinned = true
			break
		}
	}

	if !foundBesidePinned {
		t.Fatalf("expected toast beside pinned in 80x24 header, got:\n%s", header)
	}

	// Live countdown transitions from "valid in" -> "valid for" -> cleared at expiry.
	now := fixedNow
	m.nowFunc = func() time.Time { return now }
	m.settings.autoLock = 0

	// Advance 23s: 1s until next code becomes valid.
	now = fixedNow.Add(23 * time.Second)

	_, _ = m.Update(TickMsg(now))
	if want := "✓ Copied GitHub:ci · valid in 1s"; m.toast != want {
		t.Fatalf("got toast %q, want %q", m.toast, want)
	}

	// Advance 1s: next code is now valid for full 30s.
	now = fixedNow.Add(24 * time.Second)

	_, _ = m.Update(TickMsg(now))
	if want := "✓ Copied GitHub:ci · valid for 30s"; m.toast != want {
		t.Fatalf("got toast %q, want %q", m.toast, want)
	}

	// Advance to expiry: notification clears automatically.
	now = fixedNow.Add(54 * time.Second)

	_, _ = m.Update(TickMsg(now))
	if m.toast != "" || m.copied != nil {
		t.Fatalf("expected toast cleared at expiry, got toast=%q copied=%+v", m.toast, m.copied)
	}
}

func TestRowCopyFeedback(t *testing.T) {
	origWrite := writeClipboard

	t.Cleanup(func() { writeClipboard = origWrite })

	writeClipboard = func(string) error { return nil }

	for _, width := range []int{80, 34} {
		t.Run(fmt.Sprintf("width_%d", width), func(t *testing.T) {
			items := []account.Entry{
				{
					Issuer:    iconGitHub,
					Account:   "alice",
					Secret:    testTUIPrivacySecret,
					Period:    30,
					Digits:    6,
					Algorithm: account.AlgoSHA1,
					PinOrder:  1,
				},
				{
					Issuer:    "stripe",
					Account:   "dev",
					Secret:    testTUIPrivacySecret,
					Period:    30,
					Digits:    6,
					Algorithm: account.AlgoSHA1,
				},
			}

			now := time.Unix(27, 0) // 3s remaining
			m := newTUIAt(items, func() time.Time { return now })
			m.width = width
			m.height = 24
			m.settings.smartCopy = 5 * time.Second

			// Find row indices for pinned and unpinned items.
			pinnedIdx, otherIdx := -1, -1

			for i := range m.rows {
				if m.rows[i].item == nil {
					continue
				}

				if m.rows[i].item.Issuer == "github" {
					pinnedIdx = i
				} else {
					otherIdx = i
				}
			}

			if pinnedIdx < 0 || otherIdx < 0 {
				t.Fatalf("missing rows: pinnedIdx=%d otherIdx=%d", pinnedIdx, otherIdx)
			}

			// Smart copy wait shows ⧗ on the waiting row.
			m.cursor = pinnedIdx
			_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

			row := ansi.Strip(m.columns(width, pinnedIdx))
			if !strings.Contains(row, "⧗") {
				t.Fatalf("expected waiting glyph ⧗ on row, got %q", row)
			}

			// Copying pinned item while cursor is on the other row shows ✓ on pinned row only.
			m.cursor = otherIdx
			now = time.Unix(30, 0)
			_, _ = m.Update(pendingCopyMsg{label: "github:alice", gen: m.copyGen})

			pinnedRow := ansi.Strip(m.columns(width, pinnedIdx))
			if !strings.Contains(pinnedRow, "✓") {
				t.Fatalf("expected copied glyph ✓ on pinned row, got %q", pinnedRow)
			}

			unselectedCol := strings.Index(pinnedRow, "✓")

			// Moving cursor onto the copied row keeps ✓ in the same column.
			m.cursor = pinnedIdx

			selectedRow := ansi.Strip(m.columns(width, pinnedIdx))
			if selectedCol := strings.Index(selectedRow, "✓"); selectedCol != unselectedCol {
				t.Fatalf(
					"expected ✓ in same column when selected (%d) vs unselected (%d): %q vs %q",
					selectedCol,
					unselectedCol,
					selectedRow,
					pinnedRow,
				)
			}

			m.cursor = otherIdx

			otherRow := ansi.Strip(m.columns(width, otherIdx))
			if strings.Contains(otherRow, "✓") || !strings.Contains(otherRow, "▌") {
				t.Fatalf("expected cursor ▌ without ✓ on other row, got %q", otherRow)
			}

			// Still visible while the copied code is valid.
			now = time.Unix(59, 0)
			_, _ = m.Update(TickMsg(now))

			if got := ansi.Strip(m.columns(width, pinnedIdx)); !strings.Contains(got, "✓") {
				t.Fatalf("expected ✓ to remain until code expires, got %q", got)
			}

			// Clears once the copied code expires.
			now = time.Unix(60, 0)
			_, _ = m.Update(TickMsg(now))

			got := ansi.Strip(m.columns(width, pinnedIdx))
			if strings.Contains(got, "✓") {
				t.Fatalf("expected ✓ to clear after code expires, got %q", got)
			}

			if width >= compactColumnsMinWidth && !strings.Contains(got, "1") {
				t.Fatalf("expected pin badge 1 to return after ✓ clears, got %q", got)
			}
		})
	}
}

func TestHOTPCopy(t *testing.T) {
	old := writeClipboard

	t.Cleanup(func() { writeClipboard = old })
	path := t.TempDir() + "/vault.enc"

	v, err := vault.NewVault(path, "password")
	if err != nil {
		t.Fatal(err)
	}

	if err := v.Add(account.Entry{Type: account.TypeHOTP, Issuer: testGitHubIssuer, Secret: testCopySecret, Counter: 42}, false); err != nil {
		t.Fatal(err)
	}

	stale, err := vault.OpenExisting(path, "password")
	if err != nil {
		t.Fatal(err)
	}

	m := newTUIModel(v.List())
	m.unlocked = v

	detail := ansi.Strip(m.detail(30))
	if !strings.Contains(detail, "Counter") || !strings.Contains(detail, "42") ||
		strings.Contains(detail, "seconds left") {
		t.Fatal("expected HOTP counter in detail")
	}

	writes := 0
	writeClipboard = func(string) error { writes++; return nil }

	m.copySelected(false, false)

	if writes != 1 || m.accounts[0].Counter != 43 || !strings.Contains(m.toast, "Copied") ||
		strings.Contains(m.toast, "valid") {
		t.Fatal("incorrect HOTP copy or toast")
	}

	// A concurrent save must survive a failed clipboard write and rollback.
	writeClipboard = func(string) error {
		other, err := vault.OpenExisting(path, "password")
		if err != nil {
			t.Fatal(err)
		}

		if err := other.SetPins([]string{testGitHubIssuer}); err != nil {
			t.Fatal(err)
		}

		return errClipboardWrite
	}

	if cmd := m.copySelected(false, true); cmd != nil ||
		!strings.Contains(m.toast, "could not be restored") ||
		m.accounts[0].Counter != 44 {
		t.Fatal("failed rollback was not reported")
	}

	writeClipboard = func(string) error { writes++; return nil }
	m = newTUIModel(stale.List())

	m.unlocked = stale
	if cmd := m.copySelected(false, true); cmd != nil || writes != 1 ||
		!strings.Contains(m.toast, vault.ErrVaultChanged.Error()) {
		t.Fatal("stale copy did not stop with an error")
	}
}

func TestClipboardCleanupOnExit(t *testing.T) {
	const failure = "schedule failure"

	oldWrite, oldSchedule := writeClipboard, scheduleClipboardClear

	t.Cleanup(func() { writeClipboard, scheduleClipboardClear = oldWrite, oldSchedule })

	for _, action := range []string{"quit", "copy and quit", "lock vault", "switch", failure} {
		t.Run(action, func(t *testing.T) {
			now := time.Unix(10, 0)
			m := newTUIAt(
				[]account.Entry{
					{Issuer: testGitHubIssuer, Secret: testCopySecret, Period: 30, Digits: 6},
				},
				func() time.Time { return now },
			)
			m.settings.clipboardClear = 30 * time.Second

			var (
				clip, scheduled string
				delay           time.Duration
			)

			m.readClip = func() string { return clip }
			writeClipboard = func(s string) error { clip = s; return nil }
			scheduleClipboardClear = func(s string, d time.Duration) error {
				if action == failure {
					return errClipboardWrite
				}

				scheduled, delay = s, d

				return nil
			}
			quit := action == "copy and quit"

			cmd := m.finishCopy(&m.accounts[0], false, quit)
			if cmd == nil || clip == "" {
				t.Fatal("copy failed")
			}

			want := 30 * time.Second
			if !quit {
				now = now.Add(time.Second)
				m.Update(TickMsg(now))

				want -= time.Second

				switch action {
				case "lock vault":
					m.lock()
				case "switch":
					m.applySwitchedVault(workVaultName, "vault-work.enc", &vault.Vault{})
				}

				_, cmd = m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
			}

			if cmd == nil {
				t.Fatal("no exit command")
			}

			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Fatal("did not quit")
			}

			var warnings strings.Builder
			m.flushPendingClipboardClear(&warnings)

			if action == failure {
				if clip == "" ||
					!strings.Contains(warnings.String(), "could not schedule clipboard clear") ||
					strings.Contains(warnings.String(), clip) {
					t.Fatal("expected warning without erasing or disclosing the code")
				}

				return
			}

			if scheduled == "" || scheduled != clip || delay != want {
				t.Fatalf("expected cleanup in %s, got %s", want, delay)
			}
		})
	}
}
