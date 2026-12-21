//nolint:testpackage // Exercise private TUI model state.
package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otp"
)

func (m *tuiModel) isPinned(label string) bool {
	for i := range m.accounts {
		if m.accounts[i].Label() == label {
			return m.accounts[i].IsPinned()
		}
	}

	return false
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
