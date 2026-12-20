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
	"1password":      {glyph: "\U000f0881", color: lipgloss.Color("#3b82f6")},
	"airbnb":         {glyph: "\uef93", color: lipgloss.Color("#ff5a5f")},
	"amazon":         {glyph: "\uf270", color: lipgloss.Color("#ff9900")},
	"android":        {glyph: "\uf17b", color: lipgloss.Color("#3ddc84")},
	"apple":          {glyph: "\uf179", color: lipgloss.Color("#ffffff")},
	"arch linux":     {glyph: "\ue732", color: lipgloss.Color("#1793d1")},
	"atlassian":      {glyph: "\uef32", color: iconBlueColor},
	"aws":            {glyph: "\uf0ef", color: lipgloss.Color("#ff9900")},
	"azure":          {glyph: "\ue754", color: lipgloss.Color("#50acff")},
	"battle.net":     {glyph: "\uef94", color: lipgloss.Color("#148eff")},
	"behance":        {glyph: "\uf1b4", color: lipgloss.Color("#1769ff")},
	"bitbucket":      {glyph: "\uf171", color: iconBlueColor},
	"canva":          {glyph: "\ue77c", color: lipgloss.Color("#00c4cc")},
	"circleci":       {glyph: "\ue78c", color: lipgloss.Color("#343434")},
	"cloudflare":     {glyph: "\ue792", color: lipgloss.Color("#f6821f")},
	"codepen":        {glyph: "\uf1cb", color: lipgloss.Color("#ffffff")},
	"confluence":     {glyph: "\uef3f", color: iconBlueColor},
	"datadog":        {glyph: "\ue902", color: lipgloss.Color("#9b59b6")},
	"debian":         {glyph: "\ue77d", color: lipgloss.Color("#d70a53")},
	"digitalocean":   {glyph: "\ue7ae", color: lipgloss.Color("#409cff")},
	"discord":        {glyph: "\uf1ff", color: lipgloss.Color("#8492ff")},
	"docker":         {glyph: "\uf21f", color: lipgloss.Color("#2496ed")},
	"dribbble":       {glyph: "\uf17d", color: lipgloss.Color("#ea4c89")},
	"dropbox":        {glyph: "\uf16b", color: lipgloss.Color("#599aff")},
	"ebay":           {glyph: "\uedbe", color: lipgloss.Color("#e53238")},
	"etsy":           {glyph: "\uf2d7", color: lipgloss.Color("#f56400")},
	"evernote":       {glyph: "\U000f0204", color: lipgloss.Color("#00a82d")},
	"facebook":       {glyph: "\uf09a", color: lipgloss.Color("#589aff")},
	"fedora":         {glyph: "\uef46", color: lipgloss.Color("#51a2da")},
	"figma":          {glyph: "\uef47", color: lipgloss.Color("#f24e1e")},
	"firebase":       {glyph: "\ue787", color: lipgloss.Color("#ffca28")},
	"firefox":        {glyph: "\uf269", color: lipgloss.Color("#ff7139")},
	"fly.io":         {glyph: "\ued43", color: lipgloss.Color("#a855f7")},
	"github":         {glyph: "\uf09b", color: lipgloss.Color("#ffffff")},
	"gitlab":         {glyph: "\uf296", color: lipgloss.Color("#fc6d26")},
	"google":         {glyph: "\uf1a0", color: lipgloss.Color("#669df6")},
	"google cloud":   {glyph: "\ue7f1", color: lipgloss.Color("#4285f4")},
	"grafana":        {glyph: "\ue7f3", color: lipgloss.Color("#f46800")},
	"hacker news":    {glyph: "\uf1d4", color: lipgloss.Color("#ff6600")},
	"heroku":         {glyph: "\ue77b", color: lipgloss.Color("#79589f")},
	"hubspot":        {glyph: "\uf2e8", color: lipgloss.Color("#ff7a59")},
	"instagram":      {glyph: "\uf16d", color: lipgloss.Color("#e668a8")},
	"intercom":       {glyph: "\uef54", color: lipgloss.Color("#3b82f6")},
	"itch.io":        {glyph: "\uef99", color: lipgloss.Color("#fa5c5c")},
	"jetbrains":      {glyph: "\ue808", color: lipgloss.Color("#ff318c")},
	"jira":           {glyph: "\uef56", color: iconBlueColor},
	"keybase":        {glyph: "\uedbf", color: lipgloss.Color("#ff6f21")},
	"lastpass":       {glyph: "\U000f0446", color: lipgloss.Color("#d32d27")},
	"linkedin":       {glyph: "\uf0e1", color: lipgloss.Color("#409cff")},
	"linode":         {glyph: "\uf2b8", color: lipgloss.Color("#00a95c")},
	"mailchimp":      {glyph: "\uee67", color: lipgloss.Color("#ffe01b")},
	"mastodon":       {glyph: "\uedc0", color: lipgloss.Color("#6364ff")},
	"medium":         {glyph: "\uf23a", color: lipgloss.Color("#ffffff")},
	"microsoft":      {glyph: "\ued04", color: lipgloss.Color("#54b6ff")},
	"mongodb":        {glyph: "\ue7a4", color: lipgloss.Color("#47a248")},
	"netflix":        {glyph: "\U000f0746", color: lipgloss.Color("#e50914")},
	"netlify":        {glyph: "\ue83c", color: lipgloss.Color("#00c7b7")},
	"nintendo":       {glyph: "\U000f07e1", color: lipgloss.Color("#e60012")},
	"notion":         {glyph: "\ue848", color: lipgloss.Color("#ffffff")},
	"npm":            {glyph: "\ued0e", color: lipgloss.Color("#ff6060")},
	"okta":           {glyph: "\ue850", color: lipgloss.Color("#007dc1")},
	"oracle":         {glyph: "\ue859", color: lipgloss.Color("#f80000")},
	"patreon":        {glyph: "\ued13", color: lipgloss.Color("#ff674d")},
	"paypal":         {glyph: "\uf1ed", color: lipgloss.Color("#45b8ed")},
	"pinterest":      {glyph: "\uf0d2", color: lipgloss.Color("#e60023")},
	"playstation":    {glyph: "\ued18", color: lipgloss.Color("#0070d1")},
	"plex":           {glyph: "\U000f06ba", color: lipgloss.Color("#e5a00d")},
	"postman":        {glyph: "\ue86b", color: lipgloss.Color("#ff6c37")},
	"product hunt":   {glyph: "\uf288", color: lipgloss.Color("#da552f")},
	"pypi":           {glyph: "\ue878", color: lipgloss.Color("#3775a9")},
	"quora":          {glyph: "\uf2c4", color: lipgloss.Color("#b92b27")},
	"railway":        {glyph: "\ue883", color: lipgloss.Color("#c084fc")},
	"red hat":        {glyph: "\uef5d", color: lipgloss.Color("#ee0000")},
	"reddit":         {glyph: "\uf1a1", color: lipgloss.Color("#ff5700")},
	"salesforce":     {glyph: "\uef9a", color: lipgloss.Color("#00b5f7")},
	"sentry":         {glyph: "\ue89f", color: lipgloss.Color("#a88bfa")},
	"signal":         {glyph: "\U000f04a2", color: lipgloss.Color("#3a76f0")},
	"skype":          {glyph: "\uf17e", color: lipgloss.Color("#00aff0")},
	"slack":          {glyph: "\uf198", color: lipgloss.Color("#e879b4")},
	"snapchat":       {glyph: "\uf2ab", color: lipgloss.Color("#fffc00")},
	"soundcloud":     {glyph: "\uf1be", color: lipgloss.Color("#ff5500")},
	"spotify":        {glyph: "\uf1bc", color: lipgloss.Color("#1ed760")},
	"stack exchange": {glyph: "\uf18d", color: lipgloss.Color("#1e5397")},
	"stack overflow": {glyph: "\uf16c", color: lipgloss.Color("#f48024")},
	"steam":          {glyph: "\uf1b6", color: lipgloss.Color("#66c0f4")},
	"strava":         {glyph: "\ued52", color: lipgloss.Color("#fc4c02")},
	"stripe":         {glyph: "\ued53", color: lipgloss.Color("#a59cff")},
	"supabase":       {glyph: "\ue8b6", color: lipgloss.Color("#3ecf8e")},
	"telegram":       {glyph: "\uf2c6", color: lipgloss.Color("#46b7ec")},
	"terraform":      {glyph: "\ue8bd", color: lipgloss.Color("#7b42bc")},
	"trello":         {glyph: "\uf181", color: lipgloss.Color("#0079bf")},
	"tumblr":         {glyph: "\uf173", color: lipgloss.Color("#35465c")},
	"twitch":         {glyph: "\uf1e8", color: lipgloss.Color("#a970ff")},
	"twitter":        {glyph: "\uf099", color: lipgloss.Color("#1da1f2")},
	"uber":           {glyph: "\ued31", color: lipgloss.Color("#ffffff")},
	"ubisoft":        {glyph: "\U000f0bda", color: lipgloss.Color("#6699ff")},
	"ubuntu":         {glyph: "\uef72", color: lipgloss.Color("#e95420")},
	"vercel":         {glyph: "\ue8d3", color: lipgloss.Color("#ffffff")},
	"vimeo":          {glyph: "\ued39", color: lipgloss.Color("#1ab7ea")},
	"vk":             {glyph: "\uf189", color: lipgloss.Color("#4c75a3")},
	"whatsapp":       {glyph: "\uf232", color: lipgloss.Color("#25d366")},
	"wikipedia":      {glyph: "\uf266", color: lipgloss.Color("#ffffff")},
	"wordpress":      {glyph: "\uf19a", color: lipgloss.Color("#54b6ff")},
	"xbox":           {glyph: "\ued3e", color: lipgloss.Color("#107c10")},
	"yahoo":          {glyph: "\uf19e", color: lipgloss.Color("#b477ff")},
	"yandex":         {glyph: "\ued3f", color: lipgloss.Color("#fc3f1d")},
	"yelp":           {glyph: "\uf1e9", color: lipgloss.Color("#d32323")},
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
	case "blizzard":
		name = "battle.net"
	case "gcp":
		name = "google cloud"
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
	case "onepassword":
		name = "1password"
	case "redhat":
		name = "red hat"
	case "x":
		name = "twitter"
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
