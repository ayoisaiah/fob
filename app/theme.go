package app

import (
	"image/color"
	"math"
	"os"
	"sync"

	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"github.com/ayoisaiah/fob/internal/config"
)

var detectDarkBackground = sync.OnceValue(func() bool {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		return true
	}

	return lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
})

func themeIsAuto(themeMode string) bool {
	return themeMode == "" || themeMode == config.ThemeAuto
}

// resolveIsDark returns whether dark colors should be used for themeMode.
// Auto mode detects from in/out, caching the default stdin/stdout probe.
func resolveIsDark(themeMode string, in, out *os.File) bool {
	switch themeMode {
	case config.ThemeLight:
		return false
	case config.ThemeDark:
		return true
	default:
		if in == os.Stdin && out == os.Stdout {
			return detectDarkBackground()
		}

		if in != nil && out != nil && isTerminal(in) && isTerminal(out) {
			return lipgloss.HasDarkBackground(in, out)
		}

		return true
	}
}

const minIconContrast = 3.0

type theme struct {
	bg               color.Color
	textColor        color.Color
	bodyColor        color.Color
	dimColor         color.Color
	accentColor      color.Color
	code             color.Color
	urgent           color.Color
	warnColor        color.Color
	panel            color.Color
	selected         color.Color
	border           color.Color
	defaultIconColor color.Color
	iconColors       map[string]color.Color
	text             lipgloss.Style
	body             lipgloss.Style
	dim              lipgloss.Style
	accent           lipgloss.Style
	warn             lipgloss.Style
	isDark           bool
}

func newTheme(isDark bool) theme {
	var t theme

	t.isDark = isDark
	if isDark {
		t.bg = lipgloss.Color("#000000")
		t.textColor = lipgloss.Color("#ffffff")
		t.bodyColor = lipgloss.Color("#bdbdc0")
		t.dimColor = lipgloss.Color("#78787b")
		t.accentColor = lipgloss.Color("#a78bfa")
		t.code = lipgloss.Color("#48b78c")
		t.urgent = lipgloss.Color("#e33238")
		t.warnColor = lipgloss.Color("#ffe54f")
		t.panel = lipgloss.Color("#18181b")
		t.selected = lipgloss.Color("#1f1f22")
		t.border = lipgloss.Color("#27272a")
	} else {
		t.bg = lipgloss.Color("#ffffff")
		t.textColor = lipgloss.Color("#18181b")
		t.bodyColor = lipgloss.Color("#3f3f46")
		t.dimColor = lipgloss.Color("#71717a")
		t.accentColor = lipgloss.Color("#7c3aed")
		t.code = lipgloss.Color("#047857")
		t.urgent = lipgloss.Color("#dc2626")
		t.warnColor = lipgloss.Color("#b45309")
		t.panel = lipgloss.Color("#f4f4f5")
		t.selected = lipgloss.Color("#e4e4e7")
		t.border = lipgloss.Color("#d4d4d8")
	}

	t.text = lipgloss.NewStyle().Foreground(t.textColor).Bold(true)
	t.body = lipgloss.NewStyle().Foreground(t.bodyColor)
	t.dim = lipgloss.NewStyle().Foreground(t.dimColor)
	t.accent = lipgloss.NewStyle().Foreground(t.accentColor)
	t.warn = lipgloss.NewStyle().Foreground(t.warnColor)

	t.iconColors = make(map[string]color.Color, len(issuerIcons))
	for name, ic := range issuerIcons {
		t.iconColors[name] = t.accessibleIconColor(ic.color)
	}

	t.defaultIconColor = t.accessibleIconColor(t.dimColor)

	return t
}

func (t *theme) accessibleIconColor(fg color.Color) color.Color {
	if contrastRatio(fg, t.bg) >= minIconContrast {
		return fg
	}

	if t.isDark {
		return t.textColor
	}

	r, g, b, _ := fg.RGBA()
	// Neutral colors like white (GitHub, Apple) have no hue to darken.
	if r == g && g == b {
		return t.textColor
	}

	const (
		channelMax = 65535.0
		maxByte    = 255
		scaleStep  = 0.05
	)

	rf, gf, bf := float64(r)/channelMax, float64(g)/channelMax, float64(b)/channelMax
	for scale := 1.0 - scaleStep; scale > 0; scale -= scaleStep {
		candidate := color.NRGBA{
			R: uint8(math.Round(rf * scale * maxByte)),
			G: uint8(math.Round(gf * scale * maxByte)),
			B: uint8(math.Round(bf * scale * maxByte)),
			A: maxByte,
		}
		if contrastRatio(candidate, t.bg) >= minIconContrast {
			return candidate
		}
	}

	return t.textColor
}

func relativeLuminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()

	return 0.2126*srgbToLinear(r) + 0.7152*srgbToLinear(g) + 0.0722*srgbToLinear(b)
}

func srgbToLinear(v uint32) float64 {
	const (
		channelMax    = 65535.0
		linearCutoff  = 0.04045
		linearDivisor = 12.92
		gammaOffset   = 0.055
		gammaScale    = 1.055
		gammaExponent = 2.4
	)

	s := float64(v) / channelMax
	if s <= linearCutoff {
		return s / linearDivisor
	}

	return math.Pow((s+gammaOffset)/gammaScale, gammaExponent)
}

func contrastRatio(fg, bg color.Color) float64 {
	l1 := relativeLuminance(fg)
	l2 := relativeLuminance(bg)

	if l1 < l2 {
		l1, l2 = l2, l1
	}

	return (l1 + 0.05) / (l2 + 0.05)
}

//nolint:ireturn // Returns huh.Theme interface expected by huh.Form.WithTheme.
func huhTheme() huh.Theme {
	const buttonPadX = 2

	return huh.ThemeFunc(func(isDark bool) *huh.Styles {
		t := newTheme(isDark)
		styles := huh.ThemeBase(isDark)

		styles.Focused.Base = styles.Focused.Base.BorderForeground(t.accentColor)
		styles.Focused.Title = t.text
		styles.Focused.Description = t.dim
		styles.Focused.ErrorIndicator = lipgloss.NewStyle().Foreground(t.urgent)
		styles.Focused.ErrorMessage = lipgloss.NewStyle().Foreground(t.urgent)
		styles.Focused.SelectSelector = t.accent
		styles.Focused.Option = t.body
		styles.Focused.TextInput.Cursor = t.accent
		styles.Focused.TextInput.Placeholder = t.dim
		styles.Focused.TextInput.Prompt = t.accent
		styles.Focused.TextInput.Text = t.text.Bold(false)
		styles.Focused.FocusedButton = lipgloss.NewStyle().
			Foreground(t.bg).
			Background(t.accentColor).
			Bold(true).
			Padding(0, buttonPadX)
		styles.Focused.BlurredButton = lipgloss.NewStyle().
			Foreground(t.bodyColor).
			Background(t.panel).
			Padding(0, buttonPadX)

		styles.Blurred = styles.Focused
		styles.Blurred.Base = styles.Blurred.Base.BorderForeground(t.border)
		styles.Blurred.Title = t.body
		styles.Blurred.NextIndicator = lipgloss.NewStyle()
		styles.Blurred.PrevIndicator = lipgloss.NewStyle()

		styles.Help.ShortKey = t.accent
		styles.Help.ShortDesc = t.body
		styles.Help.ShortSeparator = t.dim
		styles.Help.FullKey = t.accent
		styles.Help.FullDesc = t.body
		styles.Help.FullSeparator = t.dim

		return styles
	})
}
