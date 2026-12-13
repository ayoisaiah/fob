package app

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type issuerIcon struct {
	glyph string
	color lipgloss.Color
}

const iconBlueColor lipgloss.Color = "#579dff"

// Nerd Fonts glyph names and code points: https://github.com/ryanoasis/nerd-fonts/blob/master/glyphnames.json
var issuerIcons = map[string]issuerIcon{
	"amazon":         {"\uf270", "#ff9900"},
	"apple":          {"\uf179", "#ffffff"},
	"atlassian":      {"\uef32", iconBlueColor},
	"aws":            {"\uf0ef", "#ff9900"},
	"azure":          {"\ue754", "#50acff"},
	"bitbucket":      {"\uf171", iconBlueColor},
	"cloudflare":     {"\ue792", "#f6821f"},
	"digitalocean":   {"\ue7ae", "#409cff"},
	"discord":        {"\uf1ff", "#8492ff"},
	"docker":         {"\uf21f", "#2496ed"},
	"dropbox":        {"\uf16b", "#599aff"},
	"facebook":       {"\uf09a", "#589aff"},
	"figma":          {"\uef47", "#f24e1e"},
	"github":         {"\uf09b", "#ffffff"},
	"gitlab":         {"\uf296", "#fc6d26"},
	"google":         {"\uf1a0", "#669df6"},
	"instagram":      {"\uf16d", "#e668a8"},
	"jira":           {"\uef56", iconBlueColor},
	"linkedin":       {"\uf0e1", "#409cff"},
	"microsoft":      {"\ued04", "#54b6ff"},
	"npm":            {"\ued0e", "#ff6060"},
	"patreon":        {"\ued13", "#ff674d"},
	"paypal":         {"\uf1ed", "#45b8ed"},
	"reddit":         {"\uf1a1", "#ff5700"},
	"salesforce":     {"\uef9a", "#00b5f7"},
	"slack":          {"\uf198", "#e879b4"},
	"spotify":        {"\uf1bc", "#1ed760"},
	"stack overflow": {"\uf16c", "#f48024"},
	"steam":          {"\uf1b6", "#66c0f4"},
	"stripe":         {"\ued53", "#a59cff"},
	"telegram":       {"\uf2c6", "#46b7ec"},
	"twitch":         {"\uf1e8", "#a970ff"},
	"twitter":        {"\uf099", "#1da1f2"},
	"whatsapp":       {"\uf232", "#25d366"},
	"wordpress":      {"\uf19a", "#54b6ff"},
	"yahoo":          {"\uf19e", "#b477ff"},
	"youtube":        {"\uf16a", "#ff4848"},
}

func (m *tuiModel) icon(issuer string, style *lipgloss.Style) string {
	if !m.icons || issuer == "" {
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
		icon = issuerIcon{"\uf084", "#78787b"}
	}

	return style.Foreground(icon.color).Render(icon.glyph + " ")
}
