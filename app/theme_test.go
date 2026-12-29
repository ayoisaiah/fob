//nolint:testpackage // Tests unexported theme helpers and model state directly.
package app

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/config"
)

func TestThemeContrast(t *testing.T) {
	const (
		minTextContrast = 4.5
		roleDim         = "dim"
		roleUrgent      = "urgent"
		surfPanel       = "panel"
		surfSelected    = "selected"
	)

	for _, isDark := range []bool{true, false} {
		name := "light"
		if isDark {
			name = "dark"
		}

		t.Run(name, func(t *testing.T) {
			th := newTheme(isDark)

			type role struct {
				fg   color.Color
				name string
			}

			roles := []role{
				{name: "text", fg: th.textColor},
				{name: "body", fg: th.bodyColor},
				{name: roleDim, fg: th.dimColor},
				{name: "accent", fg: th.accentColor},
				{name: "code", fg: th.code},
				{name: roleUrgent, fg: th.urgent},
				{name: "warn", fg: th.warnColor},
			}

			type surface struct {
				bg   color.Color
				name string
			}

			// Every text role must meet WCAG AA (4.5:1) against the primary background.
			for _, r := range roles {
				if ratio := contrastRatio(r.fg, th.bg); ratio < minTextContrast {
					t.Errorf("%s on bg: contrast %.2f < %.2f", r.name, ratio, minTextContrast)
				}
			}

			// Against panel and selected, assert each role stays at or above 4.5:1
			// except for the brief's fixed palette pairs that sit slightly below.
			for _, s := range []surface{
				{name: surfPanel, bg: th.panel},
				{name: surfSelected, bg: th.selected},
			} {
				for _, r := range roles {
					if r.name == roleDim && s.name == surfSelected {
						continue
					}

					ratio := contrastRatio(r.fg, s.bg)

					floor := minTextContrast

					switch {
					case isDark && (r.name == roleDim || r.name == roleUrgent):
						floor = 3.7
					case !isDark && s.name == surfPanel &&
						(r.name == roleDim || r.name == roleUrgent):
						floor = 4.3
					case !isDark && s.name == surfSelected &&
						(r.name == "accent" || r.name == "code" || r.name == roleUrgent || r.name == "warn"):
						floor = 3.8
					}

					if ratio < floor {
						t.Errorf("%s on %s: contrast %.2f < %.2f", r.name, s.name, ratio, floor)
					}
				}
			}
		})
	}
}

const iconGitHub = "github"

func TestThemeIconContrastFallback(t *testing.T) {
	const iconApple = "apple"

	light := newTheme(false)
	for _, name := range []string{iconGitHub, iconApple} {
		if got := light.iconColors[name]; got != light.textColor {
			t.Errorf("light %s icon color = %v, want text color %v", name, got, light.textColor)
		}
	}

	for name, fg := range light.iconColors {
		if ratio := contrastRatio(fg, light.bg); ratio < minIconContrast {
			t.Errorf("light %s icon contrast = %.2f < %.2f", name, ratio, minIconContrast)
		}

		orig := issuerIcons[name].color
		r, g, b, _ := orig.RGBA()
		isNeutral := r == g && g == b

		if isNeutral && contrastRatio(orig, light.bg) < minIconContrast && fg != light.textColor {
			t.Errorf("light %s neutral icon = %v, want text color %v", name, fg, light.textColor)
		}

		if !isNeutral && fg == light.textColor {
			t.Errorf("light %s icon unexpectedly fell back to monochrome text color", name)
		}
	}

	dark := newTheme(true)
	for _, name := range []string{iconGitHub, iconApple} {
		if got := dark.iconColors[name]; got != lipgloss.Color("#ffffff") {
			t.Errorf("dark %s icon color = %v, want #ffffff", name, got)
		}
	}
}

func TestThemeBackgroundDetection(t *testing.T) {
	m := newTUIModel([]account.Entry{{Issuer: testGitHubName, Account: testWorkAccount}})
	if !m.theme.isDark {
		t.Fatal("expected dark theme before BackgroundColorMsg")
	}

	// Auto mode switches to light when terminal reports a white background.
	m.Update(tea.BackgroundColorMsg{Color: color.White})

	if m.theme.isDark {
		t.Fatal("expected light theme after white BackgroundColorMsg")
	}

	// Explicit dark mode ignores light BackgroundColorMsg.
	m.settings.themeMode = config.ThemeDark
	m.applyTheme(true)
	m.Update(tea.BackgroundColorMsg{Color: color.White})

	if !m.theme.isDark {
		t.Fatal("expected explicit dark theme to ignore BackgroundColorMsg")
	}
}

func TestInitRequestsBackgroundColorOnlyInAutoMode(t *testing.T) {
	m := newTUIModel(nil)
	if m.Init() == nil {
		t.Fatal("expected non-nil Init command")
	}

	m.settings.themeMode = config.ThemeLight
	m.applyTheme(false)

	msg := m.Init()()
	if _, ok := msg.(tea.BackgroundColorMsg); ok {
		t.Fatal("did not expect background color message in explicit light mode")
	}
}

func TestSelectedRowIssuerHasBackground(t *testing.T) {
	m := newTUIModel([]account.Entry{
		{
			Issuer:  testGitHubName,
			Account: testWorkAccount,
			Secret:  testTUISecret,
			Period:  30,
			Digits:  6,
		},
	})
	m.applyTheme(false)
	m.cursor = 0

	row := m.columns(80, 0)
	// Light selected background is #e4e4e7 (RGB 228, 228, 231).
	const selectedBgANSI = "48;2;228;228;231"
	if !strings.Contains(row, selectedBgANSI) {
		t.Fatalf("expected selected background %q in row: %q", selectedBgANSI, row)
	}

	// Verify the issuer name itself is wrapped with the selected background sequence.
	idx := strings.Index(row, testGitHubName)
	if idx < 0 {
		t.Fatalf("issuer missing from row: %q", row)
	}

	beforeIssuer := row[:idx]
	lastBg := strings.LastIndex(beforeIssuer, selectedBgANSI)
	lastReset := strings.LastIndex(beforeIssuer, "\x1b[m")

	if lastBg < 0 || lastReset > lastBg {
		t.Fatalf("expected selected background active on issuer text in row: %q", row)
	}
}

func TestResolveIsDark(t *testing.T) {
	for _, tc := range []struct {
		mode     string
		wantAuto bool
		wantDark bool
	}{
		{mode: "", wantAuto: true, wantDark: true},
		{mode: config.ThemeAuto, wantAuto: true, wantDark: true},
		{mode: config.ThemeDark, wantAuto: false, wantDark: true},
		{mode: config.ThemeLight, wantAuto: false, wantDark: false},
	} {
		t.Run("mode="+tc.mode, func(t *testing.T) {
			if got := themeIsAuto(tc.mode); got != tc.wantAuto {
				t.Errorf("themeIsAuto(%q) = %v, want %v", tc.mode, got, tc.wantAuto)
			}

			if got := resolveIsDark(tc.mode, nil, nil); got != tc.wantDark {
				t.Errorf("resolveIsDark(%q, nil, nil) = %v, want %v", tc.mode, got, tc.wantDark)
			}
		})
	}
}

func TestReportThemePerCommand(t *testing.T) {
	light := CreateCLIApp(nil, nil, nil)
	setReportThemeMode(light, config.ThemeLight)

	other := CreateCLIApp(nil, nil, nil)
	if !reportTheme(other).isDark {
		t.Fatal("unconfigured command inherited the light theme")
	}

	setReportThemeMode(other, config.ThemeDark)

	if reportTheme(light).isDark || !reportTheme(other).isDark {
		t.Fatal("commands did not retain independent themes")
	}
}
