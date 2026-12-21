//nolint:testpackage // Exercise private model state and the clipboard hook.
package app

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/vault"

	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/otpauth"

	tea "charm.land/bubbletea/v2"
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

func (m *tuiModel) isPinned(label string) bool {
	for i := range m.accounts {
		if m.accounts[i].Label() == label {
			return m.accounts[i].IsPinned()
		}
	}

	return false
}

func TestTUIModel_Behavior(t *testing.T) {
	items := []account.Entry{
		{
			Issuer:    "aws",
			Account:   "root",
			Secret:    testCopySecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
		{
			Issuer:    testGitHubIssuer,
			Account:   testWorkAccount,
			Secret:    "GEZDGNBVGY3TQOJQ",
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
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

func TestBuildRows(t *testing.T) {
	items := []account.Entry{
		{Issuer: "Zoo", Account: "abc", PinOrder: 2},
		{Issuer: testGitIssuer, Account: "z", PinOrder: 1},
		{Issuer: testGitIssuer, Account: "A"},
		{Issuer: testGitIssuer, Account: "b"},
		{Issuer: "Ábc", Account: "日Git"},
	}

	for _, tt := range []struct {
		name, query string
		want        []string
	}{
		{"groups", "", []string{"PINNED 2", testGitZLabel, "Zoo:abc", "", "ALL 3", "Git:A", ":b", "Ábc:日Git"}},
		{"search", "gIT", []string{"PINNED 1", testGitZLabel, "", "MATCHES 3", "Git:A", "Git:b", "Ábc:日Git"}},
		{"none", testMissing, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rows := buildRows(items, tt.query)

			var got []string

			for _, r := range rows {
				if r.item == nil {
					got = append(got, r.header)
					continue
				}

				label := r.item.Label()
				if !r.showIssuer {
					label = ":" + r.item.Account
				}

				got = append(got, label)

				if tt.query != "" {
					if r.item.Issuer == testGitIssuer &&
						!slices.Equal(r.issuerMatches, []int{0, 1, 2}) {
						t.Fatal("issuer positions")
					}

					if r.item.Issuer == "Ábc" && !slices.Equal(r.accountMatches, []int{1, 2, 3}) {
						t.Fatal("account positions")
					}
				}
			}

			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBuildRowsSearchModes(t *testing.T) {
	const (
		ghWorkLabel = "GitHub:work@example.com"
		workAccount = "work@example.com"
		gthbQuery   = "gthb"
		opsAccount  = "ops"
	)

	items := []account.Entry{
		{Issuer: testGitHubName, Account: workAccount},
		{Issuer: testGitHubName, Account: "personal@example.com"},
		{Issuer: "GitLab", Account: workAccount},
		{Issuer: gthbQuery, Account: "exact"},
		{Issuer: gthbQuery},
		{Issuer: "MyGitHub", Account: opsAccount},
		{Issuer: "gthb-tools", Account: "cli"},
	}

	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{
			name:  "full label match",
			query: "github:work",
			want:  []string{ghWorkLabel},
		},
		{
			name:  "multi-word match across issuer and account",
			query: "git work",
			want:  []string{ghWorkLabel, "GitLab:work@example.com"},
		},
		{
			name:  "fuzzy ranking puts exact, issuer, prefix, substring before fuzzy",
			query: gthbQuery,
			want: []string{
				gthbQuery,
				"gthb:exact",
				"gthb-tools:cli",
				"GitHub:personal@example.com",
				ghWorkLabel,
				"MyGitHub:ops",
			},
		},
		{
			name:  "whitespace only keeps all items",
			query: "   ",
			want: []string{
				"GitHub:personal@example.com",
				ghWorkLabel,
				"GitLab:work@example.com",
				gthbQuery,
				"gthb:exact",
				"gthb-tools:cli",
				"MyGitHub:ops",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rows := buildRows(items, tc.query)

			var got []string

			for _, r := range rows {
				if r.item != nil {
					got = append(got, r.item.Label())
				}
			}

			if !slices.Equal(got, tc.want) {
				t.Fatalf("buildRows(%q) = %v, want %v", tc.query, got, tc.want)
			}
		})
	}

	t.Run("fuzzy and multi-word highlight positions", func(t *testing.T) {
		rows := buildRows(
			[]account.Entry{{Issuer: testGitHubName, Account: workAccount}},
			"git work",
		)
		if len(rows) != 2 {
			t.Fatalf("expected header + 1 row, got %d", len(rows))
		}

		r := rows[1]
		if !slices.Equal(r.issuerMatches, []int{0, 1, 2}) ||
			!slices.Equal(r.accountMatches, []int{0, 1, 2, 3}) {
			t.Fatalf(
				"unexpected match positions: issuer=%v account=%v",
				r.issuerMatches,
				r.accountMatches,
			)
		}

		fuzzyRows := buildRows(
			[]account.Entry{{Issuer: testGitHubName, Account: opsAccount}},
			gthbQuery,
		)
		if len(fuzzyRows) != 2 {
			t.Fatalf("expected header + 1 row, got %d", len(fuzzyRows))
		}

		fr := fuzzyRows[1]
		if !slices.Equal(fr.issuerMatches, []int{0, 2, 3, 5}) || len(fr.accountMatches) != 0 {
			t.Fatalf(
				"unexpected fuzzy positions: issuer=%v account=%v",
				fr.issuerMatches,
				fr.accountMatches,
			)
		}
	})
}

func TestStartInSearchMode(t *testing.T) {
	items := []account.Entry{
		{
			Issuer:  testGitHubName,
			Account: workVaultName,
			Secret:  testTUISecret,
			Digits:  6,
			Period:  30,
		},
		{Issuer: "Stripe", Account: "ops", Secret: testTUISecret, Digits: 6, Period: 30},
	}

	m := newTUIAt(items, func() time.Time { return time.Unix(0, 0) })
	m.searching = true

	if cmd := m.Init(); cmd == nil {
		t.Fatal("expected init cmd when starting in search mode")
	}

	if !m.query.Focused() {
		t.Fatal("expected search input focused")
	}

	// Typing immediately filters without pressing '/'.
	for _, r := range "str" {
		_, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	if len(m.rows) != 2 || m.rows[1].item.Issuer != "Stripe" {
		t.Fatalf("expected filtered Stripe row, got %+v", m.rows)
	}

	// Esc clears query first, then leaves search mode.
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if !m.searching || m.query.Value() != "" {
		t.Fatal("first escape should clear search query")
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.searching || m.query.Focused() {
		t.Fatal("second escape should exit search mode")
	}

	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("third escape should quit the TUI")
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

func TestClipboard(t *testing.T) {
	old := writeClipboard
	defer func() { writeClipboard = old }()

	it := account.Entry{Issuer: "example", Period: 60, Digits: 8, Secret: testTUISecret}
	m := newTUIAt([]account.Entry{it}, func() time.Time { return time.Unix(25, 0) })

	var clip string

	writeClipboard = func(value string) error { clip = value; return nil }
	m.readClip = func() string { return clip }
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})

	want, err := otp.GenerateTOTPAt(it.Secret, 60, 8, it.Algorithm.HashFunc(), time.Unix(60, 0))
	if cmd == nil || err != nil || clip != want {
		t.Fatal("incorrect next copy")
	}

	m.Update(clearClipMsg{want})

	if clip != "" {
		t.Fatal("code left on clipboard")
	}

	clip = "other"

	m.Update(clearClipMsg{want})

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

func TestPinAndNavigation(t *testing.T) {
	m := newTUIModel([]account.Entry{{Issuer: "A"}, {Issuer: "B"}, {Issuer: "C"}})
	press := func(k string) {
		for _, r := range k {
			m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	check := func(issuer string) {
		t.Helper()

		height := m.listHeight(m.footer())
		if it := m.rows[m.cursor].item; it == nil || it.Issuer != issuer || m.cursor < m.offset ||
			m.cursor >= m.offset+height-m.effectiveListHeaderHeight(height) {
			t.Fatal("selection missing or out of view")
		}
	}

	m.Update(tea.WindowSizeMsg{Width: 100, Height: 8})
	press("j")
	press("p")
	check("B")

	if !m.isPinned("B") {
		t.Fatal("pin missing")
	}

	press("j")
	check("A")
	press("k")
	check("B")
	press("p")
	check("B")

	if m.rows[0].item == nil || len(m.rows) != 3 {
		t.Fatal("unexpected group header after last unpin")
	}

	if m.isPinned("B") {
		t.Fatal("unpin failed")
	}

	press("/")
	press("p")

	if !strings.Contains(
		ansi.Strip(m.View().Content),
		`No accounts match "p". esc clears the search, a adds one.`,
	) {
		t.Fatal("empty search missing")
	}
}

func TestJumpNavigation(t *testing.T) {
	items := []account.Entry{
		{Issuer: "A", PinOrder: 1},
		{Issuer: "B"},
		{Issuer: "C"},
		{Issuer: "D"},
		{Issuer: "E"},
	}
	m := newTUIModel(items)
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 10})

	send := func(msg tea.KeyPressMsg) {
		m.Update(msg)
	}
	press := func(s string) {
		for _, r := range s {
			send(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
	}
	assertSelected := func(want string) {
		t.Helper()

		it := m.rows[m.cursor].item
		if it == nil || it.Issuer != want {
			t.Fatalf("selected = %v, want %q", it, want)
		}
	}

	assertSelected("A")

	// Single 'g' waits for second 'g'; a different key cancels it and runs normally.
	press("gj")
	assertSelected("B")

	// G jumps to bottom.
	press("G")
	assertSelected("E")

	// gg jumps to top (skipping group header).
	press("gg")
	assertSelected("A")

	// End jumps to bottom, Home jumps to top.
	send(tea.KeyPressMsg{Code: tea.KeyEnd})
	assertSelected("E")
	send(tea.KeyPressMsg{Code: tea.KeyHome})
	assertSelected("A")

	// In search mode, g/G/gg type into the query instead of jumping.
	press("/gg")

	if m.query.Value() != "gg" {
		t.Fatalf("query = %q, want %q", m.query.Value(), "gg")
	}

	// Empty list does not panic on jump.
	empty := newTUIModel(nil)
	empty.Update(tea.KeyPressMsg{Code: 'G', Text: "G"})
	empty.Update(tea.KeyPressMsg{Code: tea.KeyHome})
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

func newEditTestModel(t *testing.T, items []account.Entry) *tuiModel {
	t.Helper()

	v, err := vault.NewVault(t.TempDir()+"/vault.enc", "test-pass")
	if err != nil {
		t.Fatal(err)
	}

	for i := range items {
		if err := v.Add(items[i], false); err != nil {
			t.Fatal(err)
		}
	}

	m := newTUIModel(v.List())
	m.unlocked = v

	return m
}

func TestTUIEditLabelLimits(t *testing.T) {
	item := account.Entry{
		Issuer: strings.Repeat("x", 32), Account: strings.Repeat("y", 64),
		Secret: testTUISecret, Digits: 6, Period: 1234567, Algorithm: account.AlgoSHA1,
	}
	m := newEditTestModel(t, []account.Entry{item})
	m.startEdit()
	m.edit.issuer.SetValue(strings.Repeat("x", 33))
	m.edit.account.SetValue(strings.Repeat("y", 65))
	m.submitEdit()

	if m.screen != screenEdit || !strings.Contains(m.edit.err, "issuer") {
		t.Fatal("expected overlong issuer to block save")
	}

	m.edit.issuer.SetValue(testGitHubName)
	m.submitEdit()

	if m.screen != screenEdit || !strings.Contains(m.edit.err, "account") {
		t.Fatal("expected overlong account to block save")
	}

	m.edit.account.SetValue(testWorkAccount)
	m.submitEdit()

	if m.screen == screenEdit || m.accounts[0].Period != item.Period {
		t.Fatal("expected corrected labels to save with unchanged period")
	}
}

func TestTUIEditView(t *testing.T) {
	items := []account.Entry{
		{
			Issuer:    testGitHubIssuer,
			Account:   testWorkAccount,
			Secret:    testTUISecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
			PinOrder:  1,
		},
		{
			Issuer:    "aws",
			Account:   "root",
			Secret:    testCopySecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
	}

	m := newEditTestModel(t, items)

	// Press 'e' to open the full edit view for the selected pinned item ("github:work").
	_, _ = m.Update(tea.KeyPressMsg{Code: 'e', Text: "e"})
	if m.screen != screenEdit || m.edit == nil || m.edit.target != testGitHubWork {
		t.Fatalf(
			"expected edit view for github:work, got editing=%v edit=%+v",
			m.screen == screenEdit,
			m.edit,
		)
	}

	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"Edit Account", "Issuer", "Account", "Secret", "Algorithm", "Digits", "Period (s)", "ctrl+r show"} {
		if !strings.Contains(view, want) {
			t.Fatalf("expected %q in edit view, got:\n%s", want, view)
		}
	}

	// Secret should be masked by default, and ctrl+r should reveal it.
	if strings.Contains(view, testTUISecret) {
		t.Fatal("expected secret to be masked by default in edit view")
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})

	revealed := ansi.Strip(m.View().Content)
	if !strings.Contains(revealed, testTUISecret) || !strings.Contains(revealed, "ctrl+r hide") {
		t.Fatalf("expected secret revealed after ctrl+r, got:\n%s", revealed)
	}

	// Pressing esc cancels without modifying accounts.
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.screen == screenEdit || m.edit != nil {
		t.Fatal("expected esc to exit edit view")
	}

	// Re-open edit view and update every field.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'e', Text: "e"})
	m.edit.issuer.SetValue("gitlab")
	m.edit.account.SetValue("personal")
	m.edit.secret.SetValue("GEZDGNBVGY3TQOJQ")

	// Tab to Algorithm (issuer -> account -> secret -> algorithm) and cycle to SHA256.
	for range 3 {
		_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})

	// Tab to Digits and cycle to 7, then 8.
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyRight})

	// Tab to Period and set to 60.
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m.edit.period.SetValue("60")

	// Focusing a sensitive OTP setting should display the warning.
	warnView := ansi.Strip(m.View().Content)
	if !strings.Contains(warnView, "changing these may break codes") {
		t.Fatalf(
			"expected OTP settings warning when sensitive field focused/modified, got:\n%s",
			warnView,
		)
	}

	// Try colliding with existing account "aws:root" first to verify error handling.
	m.edit.issuer.SetValue("aws")
	m.edit.account.SetValue("root")
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	// First enter asks for confirmation on sensitive OTP changes; second enter hits duplicate check.
	if m.screen != screenEdit || !m.edit.confirmSensitive {
		t.Fatalf(
			"expected confirmation prompt for modified OTP settings, got editing=%v confirm=%v",
			m.screen == screenEdit,
			m.edit.confirmSensitive,
		)
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen != screenEdit || !strings.Contains(m.edit.err, "already exists") {
		t.Fatalf(
			"expected duplicate error in edit view, got editing=%v err=%q",
			m.screen == screenEdit,
			m.edit.err,
		)
	}

	// Fix label and save (requires confirmation since OTP settings were modified).
	m.edit.issuer.SetValue("gitlab")
	m.edit.account.SetValue("personal")
	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen != screenEdit || !m.edit.confirmSensitive {
		t.Fatal("expected confirmation prompt before saving modified OTP settings")
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.screen == screenEdit || m.edit != nil {
		t.Fatal("expected edit view to close after confirmation")
	}

	if !m.isPinned("gitlab:personal") || m.isPinned(testGitHubWork) {
		t.Fatal("expected pin to follow edited account")
	}

	if !m.mixedPeriods {
		t.Fatal("expected mixedPeriods to become true after changing period to 60s")
	}

	sel := m.rows[m.cursor].item
	if sel == nil || sel.Label() != "gitlab:personal" || sel.Secret != "GEZDGNBVGY3TQOJQ" ||
		sel.Algorithm != account.AlgoSHA256 || sel.Digits != 8 || sel.Period != 60 {
		t.Fatalf("expected all edited fields to be saved, got %+v", sel)
	}
}

func TestTUICopyAndQuit(t *testing.T) {
	items := []account.Entry{
		{
			Issuer:    testGitHubIssuer,
			Account:   testWorkAccount,
			Secret:    testCopySecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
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
		{
			Issuer:    testGitHubIssuer,
			Account:   testWorkAccount,
			Secret:    testCopySecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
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
		{
			Issuer:    testTUIPrivacyIssuer,
			Account:   testTUIPrivacyAccount,
			Secret:    testCopySecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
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

func TestPinnedReorderAndNumberShortcuts(t *testing.T) {
	origClip := writeClipboard
	defer func() { writeClipboard = origClip }()

	var copied string

	writeClipboard = func(text string) error {
		copied = text
		return nil
	}

	fixedNow := time.Unix(1_700_000_010, 0).UTC()
	items := []account.Entry{
		{
			Issuer:    "Alpha",
			Account:   "a",
			Secret:    "JBSWY3DPEHPK3PXP",
			Algorithm: account.AlgoSHA1,
			Digits:    6,
			Period:    30,
			PinOrder:  1,
		},
		{
			Issuer:    "Beta",
			Account:   "b",
			Secret:    "MFRGGZDFMZTWQ2LKNNWG23TPOBYXE43U",
			Algorithm: account.AlgoSHA1,
			Digits:    6,
			Period:    30,
			PinOrder:  1,
		},
		{
			Issuer:    "Gamma",
			Account:   "c",
			Secret:    "KRSXG5CTMVRXEZLUKN2XAZLSKNSWG4TFOQ",
			Algorithm: account.AlgoSHA1,
			Digits:    6,
			Period:    30,
		},
	}

	m := newTUIAt(items, func() time.Time { return fixedNow })

	pinnedLabels := func() []string {
		var out []string

		for _, r := range m.rows {
			if r.pinIndex > 0 && r.item != nil {
				out = append(out, r.item.Label())
			}
		}

		return out
	}

	const (
		alphaLabel = "Alpha:a"
		betaLabel  = "Beta:b"
	)

	if got := pinnedLabels(); !slices.Equal(got, []string{alphaLabel, betaLabel}) {
		t.Fatalf("initial pinned order = %v", got)
	}

	// Move Alpha down below Beta with J; cursor follows Alpha.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'J', Text: "J"})

	if got := pinnedLabels(); !slices.Equal(got, []string{betaLabel, alphaLabel}) {
		t.Fatalf("after J pinned order = %v", got)
	}

	if m.rows[m.cursor].item == nil || m.rows[m.cursor].item.Label() != alphaLabel {
		t.Fatalf("expected cursor to follow %s, got %+v", alphaLabel, m.rows[m.cursor].item)
	}

	// Pressing 1 copies Beta (slot 1), pressing 2 copies Alpha (slot 2).
	wantBeta, err := otp.GenerateTOTPAt(
		items[1].Secret,
		30,
		6,
		items[1].Algorithm.HashFunc(),
		fixedNow,
	)
	if err != nil {
		t.Fatal(err)
	}

	wantAlpha, err := otp.GenerateTOTPAt(
		items[0].Secret,
		30,
		6,
		items[0].Algorithm.HashFunc(),
		fixedNow,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: '1', Text: "1"})

	if copied != wantBeta {
		t.Fatalf("slot 1 copied %q, want Beta %q", copied, wantBeta)
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: '2', Text: "2"})

	if copied != wantAlpha {
		t.Fatalf("slot 2 copied %q, want Alpha %q", copied, wantAlpha)
	}

	// Move Alpha back up with K.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'K', Text: "K"})

	if got := pinnedLabels(); !slices.Equal(got, []string{"Alpha:a", "Beta:b"}) {
		t.Fatalf("after K pinned order = %v", got)
	}

	// In search mode, digits type into the query instead of copying.
	copied = ""
	_, _ = m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	_, _ = m.Update(tea.KeyPressMsg{Code: '1', Text: "1"})

	if m.query.Value() != "1" || copied != "" {
		t.Fatalf(
			"in search mode expected query='1' copied='', got query=%q copied=%q",
			m.query.Value(),
			copied,
		)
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

func TestTUIQROverlay(t *testing.T) {
	items := []account.Entry{
		{
			Issuer:    testGitHubIssuer,
			Account:   testWorkAccount,
			Secret:    testCopySecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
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

func TestTUIAddManualAndValidation(t *testing.T) {
	items := []account.Entry{
		{
			Issuer:    testGitHubName,
			Account:   testWorkAccount,
			Secret:    testTUISecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
	}

	m := newEditTestModel(t, items)
	m.readEnrollClip = func() (*account.Entry, error) { return nil, otpauth.ErrClipboardEmpty }
	m.settings.defaults = account.Entry{
		Algorithm: account.AlgoSHA256,
		Digits:    8,
		Period:    60,
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if m.screen != screenEdit || m.edit == nil || !m.edit.creating || m.edit.fromClipboard {
		t.Fatalf("expected add form in manual mode, got screen=%v edit=%+v", m.screen, m.edit)
	}

	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "Add Account") {
		t.Fatalf("expected Add Account title, got:\n%s", view)
	}

	if got := editAlgorithms[m.edit.algoIdx]; got != account.AlgoSHA256 {
		t.Fatalf("expected default algo SHA256, got %v", got)
	}

	if got := editDigits[m.edit.digitsIdx]; got != 8 {
		t.Fatalf("expected default digits 8, got %d", got)
	}

	if got := m.edit.period.Value(); got != "60" {
		t.Fatalf("expected default period 60, got %q", got)
	}

	// Empty issuer fails validation.
	m.submitEdit()

	if m.screen != screenEdit || m.edit.err == "" {
		t.Fatal("expected empty issuer to fail validation")
	}

	// Duplicate label fails via vault.Add.
	m.edit.issuer.SetValue(testGitHubName)
	m.edit.account.SetValue(testWorkAccount)
	m.edit.secret.SetValue(testCopySecret)
	m.submitEdit()

	if m.screen != screenEdit || !strings.Contains(m.edit.err, "already exists") {
		t.Fatalf("expected duplicate label error, got screen=%v err=%q", m.screen, m.edit.err)
	}

	// Duplicate secret fails via vault.Add.
	m.edit.issuer.SetValue("GitLab")
	m.edit.account.SetValue("ops")
	m.edit.secret.SetValue(testTUISecret)
	m.submitEdit()

	if m.screen != screenEdit || !strings.Contains(m.edit.err, "secret key already exists") {
		t.Fatalf("expected duplicate secret error, got screen=%v err=%q", m.screen, m.edit.err)
	}

	// Valid manual account saves directly without sensitive-confirm double-enter.
	m.edit.secret.SetValue(testCopySecret)
	m.submitEdit()

	if m.screen != screenList || m.edit != nil {
		t.Fatalf("expected save to return to list, got screen=%v edit=%v", m.screen, m.edit)
	}

	if len(m.accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(m.accounts))
	}

	if m.toast != "✓ Added GitLab:ops" {
		t.Fatalf("unexpected toast %q", m.toast)
	}

	if _, ok := m.unlocked.Get("GitLab:ops"); !ok {
		t.Fatal("expected GitLab:ops saved in vault")
	}

	// Pressing esc cancels add without modifying the vault.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.screen != screenList || m.edit != nil || len(m.accounts) != 2 {
		t.Fatalf("expected esc to cancel add, got screen=%v len=%d", m.screen, len(m.accounts))
	}
}

func TestTUIAddFromClipboard(t *testing.T) {
	m := newEditTestModel(t, nil)
	m.readEnrollClip = func() (*account.Entry, error) {
		return &account.Entry{
			Issuer:    "Fastmail",
			Account:   "admin@example.com",
			Secret:    testCopySecret,
			Algorithm: account.AlgoSHA512,
			Digits:    8,
			Period:    60,
		}, nil
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if m.screen != screenEdit || m.edit == nil || !m.edit.creating || !m.edit.fromClipboard {
		t.Fatalf("expected clipboard-prefilled add form, got screen=%v edit=%+v", m.screen, m.edit)
	}

	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "From clipboard") {
		t.Fatalf("expected clipboard subtitle, got:\n%s", view)
	}

	if strings.Contains(view, "changing these may break codes") {
		t.Fatalf("did not expect edit OTP warning in add mode, got:\n%s", view)
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != screenList || len(m.accounts) != 1 ||
		m.accounts[0].Label() != "Fastmail:admin@example.com" {
		t.Fatalf(
			"expected enter to save clipboard entry, got screen=%v accounts=%+v",
			m.screen,
			m.accounts,
		)
	}

	// Clipboard migration error opens manual form with error displayed.
	m.readEnrollClip = func() (*account.Entry, error) {
		return nil, otpauth.ErrMigrationURI
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if m.screen != screenEdit || m.edit == nil || !m.edit.creating || m.edit.fromClipboard {
		t.Fatalf(
			"expected manual add form on migration URI, got screen=%v edit=%+v",
			m.screen,
			m.edit,
		)
	}

	if !strings.Contains(m.edit.err, otpauth.ErrMigrationURI.Error()) {
		t.Fatalf("expected migration URI error, got %q", m.edit.err)
	}
}

func TestTUIDeleteConfirmation(t *testing.T) {
	items := []account.Entry{
		{
			Issuer:    "Alpha",
			Account:   "one",
			Secret:    testTUISecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
		{
			Issuer:    "Beta",
			Account:   "two",
			Secret:    testCopySecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
	}

	m := newEditTestModel(t, items)

	// Open confirmation with d; cancel with n.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if m.screen != screenDelete || m.confirmDelete == nil || m.confirmDelete.label != "Alpha:one" {
		t.Fatalf(
			"expected delete confirmation for Alpha:one, got screen=%v del=%+v",
			m.screen,
			m.confirmDelete,
		)
	}

	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "Remove authenticator 'Alpha:one'?") ||
		!strings.Contains(view, "This cannot be undone.") {
		t.Fatalf("unexpected delete confirmation view:\n%s", view)
	}

	_, _ = m.Update(tea.KeyPressMsg{Code: 'n', Text: "n"})
	if m.screen != screenList || m.confirmDelete != nil || len(m.accounts) != 2 {
		t.Fatalf("expected n to cancel delete, got screen=%v len=%d", m.screen, len(m.accounts))
	}

	// Open confirmation with d; cancel with esc.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.screen != screenList || m.confirmDelete != nil || len(m.accounts) != 2 {
		t.Fatalf("expected esc to cancel delete, got screen=%v len=%d", m.screen, len(m.accounts))
	}

	// Confirm with y removes Alpha:one and selects adjacent Beta:two.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})

	_, _ = m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if m.screen != screenList || m.confirmDelete != nil {
		t.Fatalf(
			"expected return to list after delete, got screen=%v del=%+v",
			m.screen,
			m.confirmDelete,
		)
	}

	if len(m.accounts) != 1 || m.accounts[0].Label() != "Beta:two" {
		t.Fatalf("expected only Beta:two remaining, got %+v", m.accounts)
	}

	if m.toast != "✓ Removed Alpha:one" {
		t.Fatalf("unexpected toast %q", m.toast)
	}

	if m.rows[m.cursor].item == nil || m.rows[m.cursor].item.Label() != "Beta:two" {
		t.Fatalf("expected cursor on Beta:two, got %+v", m.rows[m.cursor].item)
	}

	// Confirm last remaining account with enter leaves empty vault cleanly.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})

	_, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.accounts) != 0 || len(m.rows) != 0 {
		t.Fatalf(
			"expected empty vault after removing last account, got %d accounts",
			len(m.accounts),
		)
	}

	// Pressing d on an empty vault is a safe no-op.
	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if m.screen != screenList || m.confirmDelete != nil {
		t.Fatalf("expected d on empty vault to be a no-op, got screen=%v", m.screen)
	}
}

func TestTUIAddDeleteIgnoredInSearchAndHelpListsKeys(t *testing.T) {
	items := []account.Entry{
		{
			Issuer:    testGitHubName,
			Account:   testWorkAccount,
			Secret:    testTUISecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
	}

	m := newEditTestModel(t, items)
	m.readEnrollClip = func() (*account.Entry, error) { return nil, otpauth.ErrClipboardEmpty }

	// Search mode treats a and d as query text.
	_, _ = m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	_, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})

	_, _ = m.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	if m.screen != screenList || m.query.Value() != "ad" {
		t.Fatalf(
			"expected search query 'ad' on list screen, got screen=%v query=%q",
			m.screen,
			m.query.Value(),
		)
	}

	// Full help lists both add and delete bindings.
	m.help.ShowAll = true

	helpText := ansi.Strip(m.help.View(&keys))
	if !strings.Contains(helpText, "add") || !strings.Contains(helpText, "delete") {
		t.Fatalf("expected full help to list add and delete, got:\n%s", helpText)
	}
}

func TestTUILockClearsDeleteAndPreservesEnrollHook(t *testing.T) {
	items := []account.Entry{
		{
			Issuer:    testGitHubName,
			Account:   testWorkAccount,
			Secret:    testTUISecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
	}

	called := false
	m := newEditTestModel(t, items)
	m.readEnrollClip = func() (*account.Entry, error) {
		called = true
		return nil, otpauth.ErrClipboardEmpty
	}

	m.startDelete()
	m.lock()

	if m.screen != screenLocked || m.confirmDelete != nil {
		t.Fatalf(
			"expected lock to clear confirmDelete, got screen=%v del=%+v",
			m.screen,
			m.confirmDelete,
		)
	}

	if m.readEnrollClip == nil {
		t.Fatal("expected lock to preserve readEnrollClip")
	}

	_, _ = m.readEnrollClip()

	if !called {
		t.Fatal("expected preserved readEnrollClip hook to be called")
	}
}

func TestSchemeForms(t *testing.T) {
	for _, entry := range []account.Entry{
		{Type: account.TypeHOTP, Counter: 42, Secret: testCopySecret},
		{Type: account.TypeSteam, Secret: testCopySecret},
		{Type: account.TypeYandex, PIN: "0123", Secret: testCopySecret},
	} {
		t.Run(string(entry.Type), func(t *testing.T) {
			m := newEditTestModel(t, nil)
			entry.Issuer = testGitHubIssuer
			m.readEnrollClip = func() (*account.Entry, error) { return &entry, nil }
			m.startAdd()
			m.submitEdit()

			if m.edit != nil {
				t.Fatal(m.edit.err)
			}

			m.startEdit()
			m.edit.issuer.SetValue("Renamed")
			m.submitEdit()

			if m.edit != nil {
				t.Fatalf("label edit failed: %s", m.edit.err)
			}

			entry.Issuer = "Renamed"
			if err := entry.Normalize(); err != nil {
				t.Fatal(err)
			}

			got, ok := m.unlocked.Get(entry.Label())

			entry.CreatedAt = got.CreatedAt
			if !ok || got != entry {
				t.Fatal("scheme settings changed")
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

func TestEditSchemeFields(t *testing.T) {
	m := newEditTestModel(t, []account.Entry{{Issuer: testGitHubIssuer, Secret: testCopySecret}})
	m.startEdit()
	ed := m.edit
	ed.setFocus(editFieldType)
	ed.cycleSelector(1)
	ed.moveFocus(-1)

	if ed.kind != account.TypeHOTP || ed.activeInput() != &ed.period {
		t.Fatal("expected counter field")
	}

	ed.period.SetValue("-1")
	m.submitEdit()

	if ed.err == "" || ed.confirmSensitive {
		t.Fatal("accepted invalid counter")
	}

	ed.period.SetValue("42")
	m.submitEdit()

	if !ed.confirmSensitive || m.accounts[0].Type != account.TypeTOTP {
		t.Fatal("type change did not require confirmation")
	}

	m.submitEdit()

	if m.accounts[0].Counter != 42 || m.accounts[0].Type != account.TypeHOTP {
		t.Fatal("HOTP counter lost")
	}

	m.startEdit()
	ed = m.edit
	ed.setFocus(editFieldType)
	ed.cycleSelector(1)
	ed.cycleSelector(1)
	ed.moveFocus(1)

	if ed.activeInput() != &ed.pin {
		t.Fatal("expected PIN field")
	}

	ed.pin.SetValue("0192")

	if strings.Contains(ansi.Strip(m.editView()), "0192") {
		t.Fatal("PIN exposed")
	}

	m.submitEdit()
	m.submitEdit()

	if m.accounts[0].PIN != "0192" || m.accounts[0].Counter != 0 || m.accounts[0].Digits != 8 {
		t.Fatal("wrong Yandex settings")
	}

	m.startEdit()
	m.edit.pin.SetValue("0000")
	m.submitEdit()

	if m.edit == nil || !m.edit.confirmSensitive {
		t.Fatal("PIN edit was not confirmed")
	}
}

func TestApplyThemeRestylesAllEditInputs(t *testing.T) {
	t.Parallel()

	m := newTUIModel([]account.Entry{
		{
			Issuer:    "GitHub",
			Secret:    testCopySecret,
			Period:    30,
			Digits:    6,
			Algorithm: account.AlgoSHA1,
		},
	})
	m.startEdit()
	m.applyTheme(false)

	wantBG := m.theme.panel
	for name, in := range map[string]textinput.Model{
		"issuer":  m.edit.issuer,
		"account": m.edit.account,
		"secret":  m.edit.secret,
		"period":  m.edit.period,
		"pin":     m.edit.pin,
	} {
		if got := in.Styles().Focused.Text.GetBackground(); got != wantBG {
			t.Errorf("%s focused text background = %v, want %v", name, got, wantBG)
		}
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

func TestEditConfirmationFitsNarrowTerminal(t *testing.T) {
	t.Parallel()

	m := newTUIModel(
		[]account.Entry{
			{
				Issuer:    testGitHubIssuer,
				Secret:    testCopySecret,
				Period:    30,
				Digits:    6,
				Algorithm: account.AlgoSHA1,
			},
		},
	)
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 20})
	m.startEdit()
	m.edit.period.SetValue("60")
	m.submitEdit()
	view := m.View().Content
	assertFitsTerminal(t, view, 40, 20)

	if !strings.Contains(ansi.Strip(view), "confirm") {
		t.Fatal("missing sensitive edit confirmation")
	}
}
