//nolint:testpackage // Tests unexported layout, screens, and themes directly.
package app

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

var terminalSizes = [][2]int{
	{120, 40},
	{100, 30},
	{80, 24},
	{60, 20},
	{40, 15},
	{30, 8},
	{20, 6},
}

func sizeTestItems() []account.Entry {
	const (
		personalAccount = "personal"
		opsAccount      = "ops"
	)

	items := []account.Entry{
		{
			Issuer:   testGitHubName,
			Account:  "alexandra@example-with-a-very-long-domain.test",
			PinOrder: 1,
		},
		{Issuer: testGitHubName, Account: testWorkAccount},
		{Issuer: testGitHubName, Account: personalAccount},
		{Issuer: "Cloud", Account: opsAccount, Period: 60, Digits: 8},
	}
	for i := range items {
		it := &items[i]
		it.Algorithm = account.AlgoSHA1
		it.Secret = testTUISecret

		if it.Period == 0 {
			it.Period = 30
			it.Digits = 6
		}
	}

	return items
}

func maskViewForGolden(view string, width int) string {
	masked := regexp.MustCompile(`\d{3,4} \d{3,4}`).
		ReplaceAllStringFunc(view, func(s string) string {
			return strings.Repeat("x", len(s)/2) + " " + strings.Repeat("x", len(s)/2)
		})

	lines := strings.Split(masked, "\n")
	for i, line := range lines {
		if width >= wideLayoutMinWidth {
			pane := ansi.Cut(line, width-paneWidth, width)
			if strings.ContainsAny(pane, "█▀▄") {
				line = ansi.Cut(line, 0, width-paneWidth) + " [redacted]"
			}
		}

		lines[i] = strings.TrimRight(line, " ")
	}

	return strings.Join(lines, "\n") + "\n"
}

func assertFitsTerminal(t *testing.T, view string, width, height int) {
	t.Helper()

	plain := ansi.Strip(view)
	lines := strings.Split(plain, "\n")

	if len(lines) > height {
		t.Errorf("height %d exceeds terminal height %d", len(lines), height)
	}

	for i, line := range lines {
		if w := lipgloss.Width(line); w > width {
			t.Errorf("line %d width %d exceeds terminal width %d: %q", i, w, width, line)
		}
	}
}

func TestLayoutFor(t *testing.T) {
	tests := []struct {
		name    string
		wantIDs []columnID
		width   int
	}{
		{
			name:    "wide 80",
			width:   80,
			wantIDs: []columnID{colGutter, colIssuer, colAccount, colCode, colNext},
		},
		{
			name:    "wide 60",
			width:   60,
			wantIDs: []columnID{colGutter, colIssuer, colAccount, colCode, colNext},
		},
		{
			name:    "compact 40-59",
			width:   59,
			wantIDs: []columnID{colGutter, colIssuer, colAccount, colCode},
		},
		{
			name:    "compact 40",
			width:   40,
			wantIDs: []columnID{colGutter, colIssuer, colAccount, colCode},
		},
		{
			name:    "minimal 30-39",
			width:   30,
			wantIDs: []columnID{colCombined, colCode},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cols := layoutFor(tt.width)
			if len(cols) != len(tt.wantIDs) {
				t.Fatalf("got %d columns, want %d", len(cols), len(tt.wantIDs))
			}

			total := 2 * listInset

			for i, c := range cols {
				if c.id != tt.wantIDs[i] {
					t.Errorf("col %d id = %v, want %v", i, c.id, tt.wantIDs[i])
				}

				total += c.width
			}

			if total > tt.width {
				t.Errorf("total column width %d exceeds %d", total, tt.width)
			}
		})
	}
}

func TestAllScreensFitTerminalSizes(t *testing.T) {
	items := sizeTestItems()
	fixedNow := func() time.Time { return time.Unix(18, 0) }

	selectedCode, err := otp.GenerateTOTPAt(
		items[0].Secret,
		items[0].Period,
		items[0].Digits,
		items[0].Algorithm.HashFunc(),
		fixedNow(),
	)
	if err != nil {
		t.Fatal(err)
	}

	wantCode := otp.FormatCode(selectedCode)

	const searchScreen = "search"

	screens := []struct {
		setup func(m *tuiModel)
		name  string
	}{
		{name: "list", setup: func(*tuiModel) {}},
		{name: searchScreen, setup: func(m *tuiModel) {
			m.searching = true
			m.query.Focus()
		}},
		{name: "detail", setup: func(*tuiModel) {}},
		{name: "lock", setup: func(m *tuiModel) {
			m.lock()
		}},
		{name: "edit", setup: func(m *tuiModel) {
			m.startEdit()
		}},
		{name: "add", setup: func(m *tuiModel) {
			m.readEnrollClip = func() (*account.Entry, error) { return nil, otpauth.ErrClipboardEmpty }
			m.startAdd()
		}},
		{name: "delete", setup: func(m *tuiModel) {
			m.startDelete()
		}},
		{name: "switcher", setup: func(m *tuiModel) {
			m.settings.multipleVaults = true
			m.listVaults = func() ([]string, error) {
				const workVault = "work"
				return []string{"default", workVault}, nil
			}
			m.openVaultSwitcher()
		}},
		{name: "help", setup: func(m *tuiModel) {
			m.help.ShowAll = true
		}},
	}

	for _, sc := range screens {
		for _, size := range terminalSizes {
			w, h := size[0], size[1]
			t.Run(fmt.Sprintf("%s/%dx%d", sc.name, w, h), func(t *testing.T) {
				m := newTUIAt(items, fixedNow)
				m.Update(tea.WindowSizeMsg{Width: w, Height: h})
				sc.setup(m)
				m.Update(tea.WindowSizeMsg{Width: w, Height: h})

				view := m.View().Content
				assertFitsTerminal(t, view, w, h)

				plain := ansi.Strip(view)
				if w < minTermWidth || h < minTermHeight {
					if !strings.Contains(plain, "30×8") {
						t.Errorf("expected too-small message at %dx%d, got: %q", w, h, plain)
					}

					return
				}

				if (sc.name == "list" || sc.name == searchScreen || sc.name == "detail") &&
					!strings.Contains(plain, wantCode) {
					t.Errorf(
						"selected code %q not visible in %s at %dx%d:\n%s",
						wantCode,
						sc.name,
						w,
						h,
						plain,
					)
				}
			})
		}
	}
}

func TestThemedSizeGoldenViews(t *testing.T) {
	items := sizeTestItems()
	fixedNow := func() time.Time { return time.Unix(18, 0) }

	for _, themeCase := range []struct {
		name   string
		isDark bool
	}{
		{name: "dark", isDark: true},
		{name: "light", isDark: false},
	} {
		for _, size := range terminalSizes {
			w, h := size[0], size[1]
			t.Run(fmt.Sprintf("%s/%dx%d", themeCase.name, w, h), func(t *testing.T) {
				m := newTUIAt(items, fixedNow)
				m.applyTheme(themeCase.isDark)
				m.Update(tea.WindowSizeMsg{Width: w, Height: h})

				view := ansi.Strip(m.View().Content)
				assertFitsTerminal(t, view, w, h)
				teatest.RequireEqualOutput(t, []byte(maskViewForGolden(view, w)))
			})
		}
	}
}
