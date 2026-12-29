//nolint:testpackage // Tests unexported importSelectModel state directly.
package app

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/config"
)

func TestImportSelectModel_FilterToggleConfirmAndCancel(t *testing.T) {
	entries := []account.Entry{
		{Issuer: "GitHub", Account: "eng"},
		{Issuer: "GitLab", Account: "ci"},
		{Issuer: "Fastmail", Account: "me"},
	}

	m := newAccountSelectModel(
		entries,
		"Select accounts to import",
		"import",
		true,
		config.ThemeAuto,
	)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 20})

	// All entries start selected.
	if got := m.selectedCount(); got != 3 {
		t.Fatalf("expected 3 initially selected, got %d", got)
	}

	if selected, cancelled := m.selection(); !cancelled || len(selected) != 0 {
		t.Fatal("unconfirmed picker returned default selections")
	}

	// Search for "git" -> filters to GitHub:eng and GitLab:ci.
	_, _ = m.Update(tea.KeyPressMsg{Code: '/', Text: "/"})
	for _, r := range "git" {
		_, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	if len(m.filtered) != 2 {
		t.Fatalf("expected 2 filtered entries, got %d", len(m.filtered))
	}

	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "GitHub:eng") || !strings.Contains(view, "GitLab:ci") ||
		strings.Contains(view, "Fastmail:me") {
		t.Fatalf("unexpected filtered view:\n%s", view)
	}

	// Leave search mode (first esc clears query, or we can keep query by testing toggle directly).
	// Wait: test 'a' toggles only currently visible items.
	m.searching = false
	m.query.Blur()

	_, _ = m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if got := m.selectedCount(); got != 1 {
		t.Fatalf("expected only Fastmail:me selected after toggling visible off, got %d", got)
	}

	// Toggle single visible item back on with space.
	_, _ = m.Update(tea.KeyPressMsg{Code: ' ', Text: " "})
	if got := m.selectedCount(); got != 2 {
		t.Fatalf("expected 2 selected after space toggle, got %d", got)
	}

	// Confirm with enter.
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	selected, cancelled := m.selection()
	if cmd == nil || cancelled {
		t.Fatal("expected confirmed quit")
	}

	gotLabels := make([]string, 0, len(selected))

	for i := range selected {
		gotLabels = append(gotLabels, selected[i].Label())
	}

	wantLabels := []string{"GitHub:eng", "Fastmail:me"}
	if !slices.Equal(gotLabels, wantLabels) {
		t.Fatalf("selected labels = %v, want %v", gotLabels, wantLabels)
	}

	// Cancel with esc and verify selectAll=false (used by mv --to-vault).
	m2 := newAccountSelectModel(
		entries,
		"Select accounts to move to work",
		"move",
		false,
		config.ThemeAuto,
	)
	if got := m2.selectedCount(); got != 0 {
		t.Fatalf("expected 0 initially selected when selectAll=false, got %d", got)
	}

	if v := ansi.Strip(m2.View().Content); !strings.Contains(
		v,
		"Select accounts to move to work",
	) ||
		!strings.Contains(v, "⏎ move") {
		t.Fatalf("expected custom title and confirm label in view:\n%s", v)
	}

	_, cmd = m2.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if selected, cancelled := m2.selection(); cmd == nil || !cancelled || len(selected) != 0 {
		t.Fatal("expected cancelled quit")
	}
}

func TestImportSelectModel_UnicodeAndFoldedSort(t *testing.T) {
	t.Parallel()

	entries := []account.Entry{
		{Issuer: "zebra", Account: "a"},
		{Issuer: "Accordion", Account: "b"},
		{Issuer: "Café", Account: "brew"},
	}

	m := newAccountSelectModel(entries, "Select", "ok", false, config.ThemeAuto)
	if len(m.filtered) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(m.filtered))
	}

	if got := m.entries[m.filtered[0].index].Label(); got != "Accordion:b" {
		t.Fatalf("expected case-folded sort to put Accordion:b first, got %q", got)
	}

	m.query.SetValue("café")
	m.rebuild()

	if len(m.filtered) != 1 || m.entries[m.filtered[0].index].Label() != "Café:brew" {
		t.Fatalf("expected Unicode search to match Café:brew, got %+v", m.filtered)
	}
}

func TestImportSelectModel_ThemeMode(t *testing.T) {
	t.Parallel()

	entries := []account.Entry{{Issuer: testGitHubName, Account: "eng"}}

	for _, tc := range []struct {
		name         string
		mode         string
		wantDarkInit bool
		wantRequest  bool
		wantDarkPost bool
	}{
		{
			name:         "auto",
			mode:         config.ThemeAuto,
			wantRequest:  true,
			wantDarkPost: false,
		},
		{
			name:         "explicit dark ignores light background msg",
			mode:         config.ThemeDark,
			wantDarkInit: true,
			wantRequest:  false,
			wantDarkPost: true,
		},
		{
			name:         "explicit light starts light and ignores msg",
			mode:         config.ThemeLight,
			wantDarkInit: false,
			wantRequest:  false,
			wantDarkPost: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newAccountSelectModel(entries, "Select", "ok", false, tc.mode)
			if tc.mode != config.ThemeAuto && m.theme.isDark != tc.wantDarkInit {
				t.Fatalf("initial isDark = %v, want %v", m.theme.isDark, tc.wantDarkInit)
			}

			cmd := m.Init()
			if (cmd != nil) != tc.wantRequest {
				t.Fatalf("Init cmd present = %v, want %v", cmd != nil, tc.wantRequest)
			}

			m.Update(tea.BackgroundColorMsg{Color: color.Black})

			if m.theme.isDark != (tc.mode != config.ThemeLight) {
				t.Fatalf("unexpected theme after black background for %s", tc.mode)
			}

			m.Update(tea.BackgroundColorMsg{Color: color.White})

			if m.theme.isDark != tc.wantDarkPost {
				t.Fatalf(
					"after white BackgroundColorMsg isDark = %v, want %v",
					m.theme.isDark,
					tc.wantDarkPost,
				)
			}
		})
	}
}
