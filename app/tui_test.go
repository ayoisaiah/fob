//nolint:testpackage // Exercise private model state and the clipboard hook.
package app

import (
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otp"
)

const (
	testWorkAccount  = "work"
	testTUISecret    = "MZXW6YTB"
	testGitIssuer    = "Git"
	testGitZLabel    = "Git:z"
	testGitHubName   = "GitHub"
	testGitHubIssuer = "github"
	testGitHubWork   = "github:work"
	testCopySecret   = "JBSWY3DPEHPK3PXP"
	testMissing      = "missing"
)

func testTOTPEntry(issuer, name, secret string) account.Entry {
	return account.Entry{
		Issuer: issuer, Account: name, Secret: secret,
		Digits: account.DefaultDigits, Period: account.DefaultPeriod, Algorithm: account.AlgoSHA1,
	}
}

func TestTUIModel_Behavior(t *testing.T) {
	items := []account.Entry{
		testTOTPEntry("aws", "root", testCopySecret),
		testTOTPEntry(testGitHubIssuer, testWorkAccount, "GEZDGNBVGY3TQOJQ"),
	}

	fixedNow := time.Unix(6, 0) // 24s remaining
	m := newEditTestModel(t, items)
	m.nowFunc = func() time.Time { return fixedNow }
	m.now = fixedNow

	view := m.View().Content
	if !strings.Contains(view, "2 accounts") || !strings.Contains(view, "aws") ||
		!strings.Contains(view, "root") ||
		!strings.Contains(view, "24s") {
		t.Fatal("unexpected initial TUI view")
	}

	// Resizing should update dimensions and NOT return a tick command
	_, cmd := m.Update(tea.WindowSizeMsg{Width: 45, Height: 20})
	if cmd != nil {
		t.Fatalf("expected nil cmd on WindowSizeMsg, got %v", cmd)
	}

	if m.width != 45 {
		t.Fatalf("expected width 45, got %d", m.width)
	}

	// Filter via '/' -> type "git" -> enter
	_, _ = m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})

	for _, r := range "git" {
		_, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	if len(m.rows) != 2 || m.rows[m.cursor].item.Label() != testGitHubWork {
		t.Fatal("wrong search result")
	}
	// Copy selected code with Enter (mock clipboard)
	origClip := writeClipboard
	defer func() { writeClipboard = origClip }()

	var copied string

	writeClipboard = func(text string) error {
		copied = text
		return nil
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	want, err := otp.GenerateTOTPAt(items[1].Secret, 30, 6, items[1].Algorithm.HashFunc(), fixedNow)
	if err != nil || copied != want || !strings.Contains(m.toast, "github") || !m.searching {
		t.Fatal("wrong current copy")
	}

	fixedNow = fixedNow.Add(2 * time.Second)

	_, cmd = m.Update(TickMsg(fixedNow))
	if cmd == nil || !strings.Contains(m.toast, "valid for 22s") {
		t.Fatalf("expected live countdown toast, got cmd=%v toast=%q", cmd, m.toast)
	}

	fixedNow = fixedNow.Add(22 * time.Second)
	m.Update(TickMsg(fixedNow))

	if m.toast != "" {
		t.Fatalf("toast did not expire with code: %q", m.toast)
	}

	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})

	if !m.searching || m.query.Value() != "" {
		t.Fatal("first escape should clear filter")
	}

	m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})

	if m.searching {
		t.Fatal("second escape should leave search")
	}
	// Empty state
	emptyModel := newTUIModel(nil)
	if !strings.Contains(emptyModel.View().Content, "No authenticators in vault yet") {
		t.Fatalf("expected empty-state message in view:\n%s", emptyModel.View().Content)
	}
}

func TestUnicodeLabel(t *testing.T) {
	t.Parallel()

	m := newTUIModel(
		[]account.Entry{
			{Issuer: strings.Repeat("日", 20), Secret: testTUISecret, Period: 30, Digits: 6},
		},
	)
	if view := m.View().Content; !strings.Contains(view, strings.Repeat("日", 7)) ||
		strings.Contains(view, "�") {
		t.Fatal("invalid issuer truncation")
	}
}

func TestCountdown(t *testing.T) {
	dark := newTheme(true)

	for _, tt := range []struct {
		color  color.Color
		period int
		second int
		left   int
	}{
		{period: 30, second: 24, left: 6, color: dark.code},
		{period: 30, second: 25, left: 5, color: dark.urgent},
		{period: 60, second: 25, left: 35, color: dark.code},
		{period: 60, second: 55, left: 5, color: dark.urgent},
		{period: 60, second: 60, left: 60, color: dark.code},
	} {
		m := newTUIAt(nil, func() time.Time { return time.Unix(int64(tt.second), 0) })

		left, c := m.countdown(tt.period, m.now)
		if left != tt.left || c != tt.color {
			t.Errorf("period %d second %d: got %d %v", tt.period, tt.second, left, c)
		}
	}
}

func TestFooterSingleLine(t *testing.T) {
	for _, width := range []int{100, 80, 40, 30} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			m := newTUIModel(nil)
			m.Update(tea.WindowSizeMsg{Width: width, Height: 24})

			footer := ansi.Strip(m.footer())
			if lipgloss.Height(footer) != 1 {
				t.Fatalf("footer must be 1 line at %d columns, got: %q", width, footer)
			}

			if lipgloss.Width(footer) > width {
				t.Fatalf("footer wider than %d columns: %q", width, footer)
			}

			view := ansi.Strip(m.View().Content)
			if lipgloss.Height(view) != m.height {
				t.Fatalf("view height = %d, want %d", lipgloss.Height(view), m.height)
			}
		})
	}

	// Narrow width falls back to the compact single-line help.
	m := newTUIModel(nil)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})

	got := ansi.Strip(m.footer())
	for _, part := range []string{"⏎ copy", "/ search", "? help", "q quit"} {
		if !strings.Contains(got, part) {
			t.Errorf("compact footer %q missing %q", got, part)
		}
	}
}

func TestSharedCountdown(t *testing.T) {
	for _, tc := range []struct {
		timer   string
		periods []int
	}{
		{periods: []int{30, 30}, timer: "12s"},
		{periods: []int{60, 60}, timer: "42s"},
		{periods: []int{60, 30}, timer: "12s"},
		{periods: []int{60, 90}, timer: ""},
	} {
		items := make([]account.Entry, len(tc.periods))
		for i, p := range tc.periods {
			items[i] = account.Entry{Issuer: fmt.Sprint(i), Period: p}
		}

		m := newTUIAt(items, func() time.Time { return time.Unix(18, 0) })
		m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

		header := strings.TrimSpace(ansi.Strip(m.header()))
		if strings.ContainsAny(header, "━╸") != (tc.timer != "") ||
			!strings.HasSuffix(header, tc.timer) ||
			strings.Contains(m.columns(80, -1), "TTL") {
			t.Errorf("wrong countdown or unexpected TTL for %v", tc.periods)
		}

		for i := range tc.periods {
			row := ansi.Strip(m.columns(80, i))
			if lipgloss.Width(row) != 80 {
				t.Errorf("wrong row layout for %v", tc.periods)
			}
		}
	}
}

func TestContinuousProgress(t *testing.T) {
	dark := newTheme(true)

	for _, period := range []int{30, 60} {
		previous := ""

		for left := period; left >= 0; left-- {
			bar := ansi.Strip(progress(left, period, paneContentWidth, &dark.body, &dark.dim))
			if lipgloss.Width(bar) != paneContentWidth || bar == previous {
				t.Fatalf("bar width or movement at %d/%d", left, period)
			}

			previous = bar
		}
	}

	if got := ansi.Strip(
		progress(1, 30, 15, &dark.body, &dark.dim),
	); got != "╸"+strings.Repeat("─", 14) {
		t.Fatal("expected a fractional block at one second")
	}
}

func TestIssuerIcons(t *testing.T) {
	m := newTUIModel(
		[]account.Entry{
			{Issuer: testGitHubName, Account: "a"},
			{Issuer: testGitHubName, Account: "b"},
		},
	)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	for name, want := range map[string]string{"GITHUB": "\uf09b  ", "GitHub.com": "\uf09b  ", "GitHub.example": "\uf084  ", "": ""} {
		if ansi.Strip(m.icon(name, &m.theme.body)) != want {
			t.Errorf("wrong icon for %q", name)
		}
	}

	count := func(want int) {
		t.Helper()

		if strings.Count(m.View().Content, "\uf09b") != want {
			t.Fatalf("expected %d GitHub icons", want)
		}
	}
	count(2)
	m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})

	for _, r := range "git" {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	count(3)

	m.settings.icons = false

	count(0)

	if !strings.Contains(ansi.Strip(m.View().Content), testGitHubName) {
		t.Fatal("issuer text missing")
	}
}

func TestCompactDetail(t *testing.T) {
	for _, digits := range []int{6, 8} {
		it := account.Entry{
			Issuer:    "Example",
			Account:   strings.Repeat("a", 45),
			Digits:    digits,
			Period:    60,
			Secret:    testTUISecret,
			Algorithm: account.AlgoSHA1,
		}
		m := newTUIAt([]account.Entry{it}, func() time.Time { return time.Unix(55, 0) })
		m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

		pane := ansi.Strip(m.detail(m.listHeight(m.footer())))
		if lipgloss.Width(pane) != paneWidth || !strings.Contains(pane, "5s left") ||
			!strings.Contains(pane, "y copy & quit") {
			t.Fatal("compact pane clipped")
		}

		blocks := 0

		for line := range strings.SplitSeq(pane, "\n") {
			if strings.ContainsAny(line, "█▀▄") {
				blocks++
			}
		}

		if blocks != 3 {
			t.Fatal("expected three rows of digits")
		}
	}
}

func TestHeaderTimerPlacement(t *testing.T) {
	m := newTUIAt([]account.Entry{{Period: 30}}, func() time.Time { return time.Unix(18, 0) })

	for _, height := range []int{20, 24} {
		for _, width := range []int{80, 99, 100, 120} {
			m.Update(tea.WindowSizeMsg{Width: width, Height: height})
			header := ansi.Strip(m.header())
			found := false

			for line := range strings.SplitSeq(header, "\n") {
				if strings.HasSuffix(strings.TrimRight(line, " "), "12s") {
					found = true

					if lipgloss.Width(line) != width {
						t.Fatal("timer not right aligned")
					}
				}
			}

			if found != (width < 100) {
				t.Fatalf("wrong timer visibility at %dx%d", width, height)
			}
		}
	}
}

func TestTUIQROverlay(t *testing.T) {
	items := []account.Entry{
		testTOTPEntry(testGitHubIssuer, testWorkAccount, testCopySecret),
	}

	m := newTUIAt(items, func() time.Time { return time.Unix(10, 0) })
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})

	// Open QR overlay with Q
	_, _ = m.Update(tea.KeyPressMsg{Text: "Q"})
	if m.screen != screenQR || m.qr == nil {
		t.Fatalf("expected screenQR after pressing Q, got screen=%v qr=%v", m.screen, m.qr)
	}

	view := m.View().Content
	if !strings.Contains(view, "github:work") || !strings.ContainsAny(view, "█▀▄") {
		t.Fatalf("expected QR overlay with label and blocks, got:\n%s", view)
	}

	// Small terminal shows friendly message instead of clipping
	m.Update(tea.WindowSizeMsg{Width: 30, Height: 12})

	if small := m.View().Content; !strings.Contains(small, "Terminal too small") {
		t.Fatalf("expected small terminal message, got:\n%s", small)
	}

	// Close with esc
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.screen != screenList || m.qr != nil {
		t.Fatalf(
			"expected screenList with cleared qr after esc, got screen=%v qr=%v",
			m.screen,
			m.qr,
		)
	}

	// Re-open and lock immediately with l
	_, _ = m.Update(tea.KeyPressMsg{Text: "Q"})

	_, _ = m.Update(tea.KeyPressMsg{Text: "l"})
	if m.screen != screenLocked || m.qr != nil {
		t.Fatalf(
			"expected screenLocked with cleared qr after l, got screen=%v qr=%v",
			m.screen,
			m.qr,
		)
	}

	// Resizing while locked must still update the search box width.
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	if got, want := m.query.Width(), 120-searchInputPadding; got != want {
		t.Fatalf("query width after resize while locked = %d, want %d", got, want)
	}
}
