package app

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

type issuerIcon struct {
	color color.Color
	glyph string
}

var iconBlueColor = lipgloss.Color("#579dff")

// Nerd Fonts glyph names and code points: https://github.com/ryanoasis/nerd-fonts/blob/master/glyphnames.json
var issuerIcons = map[string]issuerIcon{
	"amazon":         {glyph: "\uf270", color: lipgloss.Color("#ff9900")},
	"apple":          {glyph: "\uf179", color: lipgloss.Color("#ffffff")},
	"atlassian":      {glyph: "\uef32", color: iconBlueColor},
	"aws":            {glyph: "\uf0ef", color: lipgloss.Color("#ff9900")},
	"azure":          {glyph: "\ue754", color: lipgloss.Color("#50acff")},
	"bitbucket":      {glyph: "\uf171", color: iconBlueColor},
	"cloudflare":     {glyph: "\ue792", color: lipgloss.Color("#f6821f")},
	"digitalocean":   {glyph: "\ue7ae", color: lipgloss.Color("#409cff")},
	"discord":        {glyph: "\uf1ff", color: lipgloss.Color("#8492ff")},
	"docker":         {glyph: "\uf21f", color: lipgloss.Color("#2496ed")},
	"dropbox":        {glyph: "\uf16b", color: lipgloss.Color("#599aff")},
	"facebook":       {glyph: "\uf09a", color: lipgloss.Color("#589aff")},
	"figma":          {glyph: "\uef47", color: lipgloss.Color("#f24e1e")},
	"github":         {glyph: "\uf09b", color: lipgloss.Color("#ffffff")},
	"gitlab":         {glyph: "\uf296", color: lipgloss.Color("#fc6d26")},
	"google":         {glyph: "\uf1a0", color: lipgloss.Color("#669df6")},
	"instagram":      {glyph: "\uf16d", color: lipgloss.Color("#e668a8")},
	"jira":           {glyph: "\uef56", color: iconBlueColor},
	"linkedin":       {glyph: "\uf0e1", color: lipgloss.Color("#409cff")},
	"microsoft":      {glyph: "\ued04", color: lipgloss.Color("#54b6ff")},
	"npm":            {glyph: "\ued0e", color: lipgloss.Color("#ff6060")},
	"patreon":        {glyph: "\ued13", color: lipgloss.Color("#ff674d")},
	"paypal":         {glyph: "\uf1ed", color: lipgloss.Color("#45b8ed")},
	"reddit":         {glyph: "\uf1a1", color: lipgloss.Color("#ff5700")},
	"salesforce":     {glyph: "\uef9a", color: lipgloss.Color("#00b5f7")},
	"slack":          {glyph: "\uf198", color: lipgloss.Color("#e879b4")},
	"spotify":        {glyph: "\uf1bc", color: lipgloss.Color("#1ed760")},
	"stack overflow": {glyph: "\uf16c", color: lipgloss.Color("#f48024")},
	"steam":          {glyph: "\uf1b6", color: lipgloss.Color("#66c0f4")},
	"stripe":         {glyph: "\ued53", color: lipgloss.Color("#a59cff")},
	"telegram":       {glyph: "\uf2c6", color: lipgloss.Color("#46b7ec")},
	"twitch":         {glyph: "\uf1e8", color: lipgloss.Color("#a970ff")},
	"twitter":        {glyph: "\uf099", color: lipgloss.Color("#1da1f2")},
	"whatsapp":       {glyph: "\uf232", color: lipgloss.Color("#25d366")},
	"wordpress":      {glyph: "\uf19a", color: lipgloss.Color("#54b6ff")},
	"yahoo":          {glyph: "\uf19e", color: lipgloss.Color("#b477ff")},
	"youtube":        {glyph: "\uf16a", color: lipgloss.Color("#ff4848")},
}

func (m *tuiModel) icon(issuer string, style *lipgloss.Style) string {
	if !m.settings.icons || issuer == "" {
		return ""
	}

	name := strings.ToLower(strings.TrimSpace(issuer))
	switch name {
	case "amazon web services":
		name = "aws"
	case "github.com":
		name = "github"
	case "gitlab.com":
		name = "gitlab"
	case "gmail", "google workspace":
		name = "google"
	case "microsoft azure":
		name = "azure"
	case "microsoft 365", "office 365":
		name = "microsoft"
	}

	icon, ok := issuerIcons[name]
	if !ok {
		return style.Foreground(m.theme.defaultIconColor).Render("\uf084  ")
	}

	fg, ok := m.theme.iconColors[name]
	if !ok {
		fg = m.theme.accessibleIconColor(icon.color)
	}

	return style.Foreground(fg).Render(icon.glyph + "  ")
}
