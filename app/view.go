package app

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/nicksnyder/go-i18n/v2/i18n"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
)

const (
	paneWidth        = 40
	panePadding      = 2
	paneContentWidth = paneWidth - 2*panePadding
)

var (
	panel    = lipgloss.Color("#18181b")
	selected = lipgloss.Color("#1f1f22")
	green    = lipgloss.Color("#48b78c")
	red      = lipgloss.Color("#e33238")
	primary  = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffffff")).Bold(true)
	body     = lipgloss.NewStyle().Foreground(lipgloss.Color("#bdbdc0"))
	dim      = lipgloss.NewStyle().Foreground(lipgloss.Color("#78787b"))
	accent   = lipgloss.NewStyle().Foreground(lipgloss.Color("#a78bfa"))
	yellow   = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffe54f"))
)

const (
	urgentCountdownSecs   = 5
	wideLayoutMinWidth    = 100
	compactTimerWidth     = 12
	compactHeaderTimerPad = 6
	headerPadding         = 1
	wordmarkOuterLines    = 2
	searchBoxOuterPadding = 4
	issuerMaxWidth        = 18
	accountColumnIndex    = 2
	maxListHeaderHeight   = 2
	listDividerPadding    = 2
	maxSectionGap         = 2
	halvesPerCell         = 2
)

func countdown(period int, now time.Time) (int, color.Color) {
	left := otp.RemainingSeconds(period, now)
	if left <= urgentCountdownSecs {
		return left, red
	}

	return left, green
}

const (
	glyphTopBar   = "█▀█"
	glyphTopRight = "▀▀█"
	glyphBotRight = "▄▄█"
	glyphRightBar = "  █"
	glyphBotBar   = "█▄█"
	glyphTopLeft  = "█▀▀"
)

// Each digit occupies three columns, leaving room for two groups of four.
var blockDigits = [10][3]string{
	{glyphTopBar, "█ █", glyphBotBar},
	{"▄█ ", " █ ", "▄█▄"},
	{glyphTopRight, glyphTopLeft, "█▄▄"},
	{glyphTopRight, " ▀█", glyphBotRight},
	{"█ █", glyphTopRight, glyphRightBar},
	{glyphTopLeft, glyphTopRight, glyphBotRight},
	{glyphTopLeft, glyphTopBar, glyphBotBar},
	{glyphTopRight, glyphRightBar, glyphRightBar},
	{glyphTopBar, glyphTopBar, glyphBotBar},
	{glyphTopBar, glyphTopRight, glyphBotRight},
}

func largeCode(code string) string {
	var lines [3]string

	for i, c := range code {
		if c == ' ' {
			continue
		}

		if c < '0' || c > '9' {
			return code
		}

		for j, part := range blockDigits[c-'0'] {
			if i > 0 {
				if code[i-1] == ' ' {
					lines[j] += "   "
				} else {
					lines[j] += " "
				}
			}

			lines[j] += part
		}
	}

	return strings.Join(lines[:], "\n")
}

func progress(left, period, width int, fillStyle, trackStyle *lipgloss.Style) string {
	// Use a half-line end cap so even short timers advance in small steps.
	halves := 0
	if period > 0 && left > 0 {
		halves = 1 + (left*width*halvesPerCell-1)/period
	}

	fill := strings.Repeat("━", halves/halvesPerCell)
	if halves%halvesPerCell != 0 {
		fill += "╸"
	}

	track := strings.Repeat("─", width-(halves+1)/halvesPerCell)

	return fillStyle.Render(fill) + trackStyle.Render(track)
}

func spread(left, right string, width int, bg ...lipgloss.Style) string {
	gap := strings.Repeat(" ", max(0, width-lipgloss.Width(left)-lipgloss.Width(right)))
	if gap != "" && len(bg) > 0 {
		gap = bg[0].Render(gap)
	}

	return left + gap + right
}

var wordmark = [...]string{
	"   ▄███          ██",
	"   ██    ▄████▄  ██▄▄▄▄",
	" ▀▀██▀▀ ██    ██ ██▀  ██",
	"   ██    ▀████▀  █████▀",
}

func (m *tuiModel) headerHeight() int {
	if m.width < 80 || m.height < 24 {
		return 1
	}

	return len(wordmark) + wordmarkOuterLines // One blank line above and below the wordmark.
}

func (m *tuiModel) headerTimer(width int) string {
	if m.sharedPeriod <= 0 {
		return ""
	}

	left, timerColor := countdown(m.sharedPeriod, m.now)
	style := body.Foreground(timerColor)

	return progress(
		left,
		m.sharedPeriod,
		width,
		&style,
		&dim,
	) + style.Render(
		fmt.Sprintf(" %2ds", left),
	)
}

func (m *tuiModel) header() string {
	innerWidth := max(1, m.width-2*headerPadding)
	counts := dim.Render(localize.TWithOpts(&i18n.LocalizeConfig{
		MessageID: "tui.header.accounts",
		TemplateData: map[string]any{
			"Total":  len(m.accounts),
			"Pinned": len(m.pinned),
		},
	}))
	identity := dim.Render(
		localize.T("tui.header.vault"),
	) + primary.Render(
		m.vaultName,
	) + dim.Render(
		" · "+VersionString,
	)
	status := dim.Render(m.lockStatus())

	timer := ""
	if m.width < wideLayoutMinWidth {
		timer = m.headerTimer(compactTimerWidth)
		if timer != "" && m.showTTL {
			timer = dim.Render(localize.T("tui.header.timer_30s")) + timer
		}
	}

	if m.headerHeight() == 1 {
		if status != "" {
			if timer != "" {
				timer = status + "  " + timer
			} else {
				timer = status
			}
		}

		space := max(1, innerWidth-lipgloss.Width(timer)-compactHeaderTimerPad)

		summary := identity + "  " + counts
		if lipgloss.Width(summary) > space {
			summary = identity
		}

		return lipgloss.NewStyle().Padding(0, headerPadding).Render(
			spread(
				primary.Render("fob")+"  "+ansi.Truncate(summary, space, "…"),
				timer,
				innerWidth,
			),
		)
	}

	lines := make([]string, len(wordmark))
	for i, line := range wordmark {
		lines[i] = accent.Bold(true).Render(line)
	}

	start := lipgloss.Width(lines[2]) + 3
	lines[1] += strings.Repeat(" ", start-lipgloss.Width(lines[1])) + counts

	lines[3] += strings.Repeat(
		" ",
		start-lipgloss.Width(lines[3]),
	) + ansi.Truncate(
		identity,
		innerWidth-start-lipgloss.Width(status)-listDividerPadding,
		"…",
	)
	if status != "" {
		lines[3] = spread(lines[3], status, innerWidth)
	}

	if timer != "" {
		row := 1
		if lipgloss.Width(lines[1])+lipgloss.Width(timer)+2 > innerWidth {
			row = 2
		}

		lines[row] = spread(lines[row], timer, innerWidth)
	}

	return "\n" + lipgloss.NewStyle().
		Padding(0, headerPadding).
		Render(strings.Join(lines, "\n")) +
		"\n"
}

func (m *tuiModel) searchBox() string {
	border := lipgloss.Color("#27272a")
	count := ""

	if m.searching {
		border = lipgloss.Color("#a78bfa")
		n := 0

		for _, r := range m.rows {
			if r.item != nil {
				n++
			}
		}

		count = dim.Background(panel).Render(fmt.Sprintf("%d of %d", n, len(m.accounts)))
	}

	w := max(1, m.width-searchBoxOuterPadding)
	prompt := accent.Background(panel).Render("/ ") + m.query.View()
	gap := max(0, w-lipgloss.Width(prompt)-lipgloss.Width(count))

	return lipgloss.NewStyle().Padding(0, 1).Width(w + searchBoxOuterPadding).Background(panel).
		Border(lipgloss.RoundedBorder()).BorderForeground(border).
		Render(prompt + body.Background(panel).Render(strings.Repeat(" ", gap)) + count)
}

func formatted(it *vault.Item, now time.Time, next bool) string {
	code, err := generateCode(it, now, next)
	if err != nil {
		return "─── ───"
	}

	return otp.FormatCode(code)
}

func maskedCode(digits int) string {
	switch digits {
	case otp.MinDigits:
		return "••• •••"
	case otp.MaxDigits:
		return "•••• ••••"
	default:
		if digits <= 0 {
			return "••• •••"
		}

		return strings.Repeat("•", digits)
	}
}

func (m *tuiModel) columns(width, index int) string {
	// Gutter, issuer, account, current, next and TTL. Reserve room for eight digits.
	const inset = 1

	widths := []int{3, 19, max(1, width-47-2*inset), 10, 10, 5}
	if !m.showTTL {
		widths[2] += widths[5]
		widths = widths[:5]
	}

	values := []string{
		"",
		localize.T("tui.columns.issuer"),
		localize.T("tui.columns.account"),
		localize.T("tui.columns.code"),
		localize.T("tui.columns.next"),
		localize.T("tui.columns.ttl"),
	}
	styles := []lipgloss.Style{accent, dim, dim, dim, dim, dim}
	match := yellow

	var positions [6][]int

	if index >= 0 {
		r := m.rows[index]
		it := r.item
		left, timerColor := countdown(it.Period, m.now)
		styles[1], styles[2], styles[3], styles[5] = body, body, primary.Foreground(
			timerColor,
		), yellow

		values[1] = ""
		if r.showIssuer || m.searching || index == m.offset {
			values[1] = it.Issuer
		}

		values[2] = it.Account
		positions[1], positions[2] = r.issuerMatches, r.accountMatches

		if m.shouldMaskCode(index) {
			mask := maskedCode(it.Digits)
			values[3], values[4] = mask, mask
		} else {
			values[3], values[4] = formatted(it, m.now, false), formatted(it, m.now, true)
		}

		values[5] = ""
		if m.showTTL && it.Period != m.sharedPeriod {
			values[5] = fmt.Sprintf("%ds", left)
		}

		const maxPinShortcut = 9

		pinBadge := ""
		if !m.searching && r.pinIndex >= 1 && r.pinIndex <= maxPinShortcut {
			pinBadge = fmt.Sprintf("%d", r.pinIndex)
		}

		if index == m.cursor {
			values[0] = "▌" + pinBadge

			match = match.Background(selected)
			for i := range styles {
				styles[i] = styles[i].Background(selected)
			}
		} else if pinBadge != "" {
			values[0] = " " + pinBadge
			styles[0] = dim
		}
	}

	var line strings.Builder

	for i := range widths {
		value := values[i]

		style := styles[i]
		if len(positions[i]) > 0 {
			value = lipgloss.StyleRunes(value, positions[i], match, style)
		}

		if i == 1 {
			if index >= 0 {
				value = m.icon(values[i], &style) + value
			}

			value = ansi.Truncate(value, issuerMaxWidth, "")
		}

		if i == accountColumnIndex {
			value = ansi.Truncate(value, widths[i]-1, "…")
		}

		line.WriteString(style.Width(widths[i]).MaxWidth(widths[i]).MaxHeight(1).Render(value))
	}

	return styles[0].Padding(0, inset).Render(line.String())
}

// Reserve at least one line for the selection on very short terminals.
func listHeaderHeight(height int) int {
	return min(maxListHeaderHeight, max(0, height-1))
}

func (m *tuiModel) list(width, height int) string {
	divider := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#27272a")).
		Render(strings.Repeat("─", max(0, width-listDividerPadding)))
	divider = " " + divider

	lines := []string{m.columns(width, -1), divider}[:listHeaderHeight(height)]
	if len(m.rows) == 0 {
		message := localize.TWithOpts(&i18n.LocalizeConfig{
			MessageID:    "tui.status.no_authenticators",
			TemplateData: map[string]string{"Cmd": enrollmentCommand(m.vaultName)},
		})
		if m.searching {
			message = localize.TWithOpts(&i18n.LocalizeConfig{
				MessageID:    "tui.status.no_match",
				TemplateData: map[string]string{"Query": fmt.Sprintf("%q", m.query.Value())},
			})
		}

		lines = append(lines, body.Width(width).Render(message))
	}

	for i := m.offset; i < len(m.rows) && len(lines) < height; i++ {
		r := m.rows[i]
		if r.item != nil {
			lines = append(lines, m.columns(width, i))
			continue
		}

		label := r.header
		if label == "" {
			if i > m.offset {
				lines = append(lines, divider)
			}

			continue
		}

		if m.searching {
			label = strings.Replace(
				label,
				localize.T("tui.group.all")+" ",
				localize.T("tui.group.matches")+" ",
				1,
			)
		}

		lines = append(lines, dim.Render("   "+label))
	}

	return lipgloss.NewStyle().
		Width(width).
		Height(height).
		MaxHeight(height).
		Render(strings.Join(lines, "\n"))
}

func (m *tuiModel) notice() string {
	style := body.Foreground(red)
	if strings.HasPrefix(m.toast, "✓") {
		style = body.Foreground(green)
	}

	if m.width >= wideLayoutMinWidth {
		style = style.Background(panel)
	}

	return style.Render(m.toast)
}

func (m *tuiModel) detail(height int) string {
	const inner = paneContentWidth

	title, text, muted := primary.Background(panel), body.Background(panel), dim.Background(panel)

	var content string

	if len(m.rows) > 0 {
		it := m.rows[m.cursor].item
		left, timerColor := countdown(it.Period, m.now)
		field := func(label string, value any) string {
			return muted.Render(fmt.Sprintf("%-14s", label)) + text.Render(fmt.Sprint(value))
		}

		action := localize.T("tui.detail.pin")
		if m.pinned[it.Label()] {
			action = localize.T("tui.detail.unpin")
		}

		name := title.Render(it.Issuer)
		if it.Account != "" {
			name = text.Render(it.Issuer) + "\n" + title.Render(it.Account)
		}

		name = m.icon(it.Issuer, &text) + name

		currentCode, nextCode := maskedCode(it.Digits), maskedCode(it.Digits)
		if !m.shouldMaskCode(m.cursor) {
			currentCode, nextCode = formatted(it, m.now, false), formatted(it, m.now, true)
		}

		code := largeCode(currentCode)
		digits := title.Foreground(timerColor).Width(inner).Align(lipgloss.Center).Render(code)
		fillStyle := text.Foreground(timerColor)
		bar := progress(left, it.Period, inner, &fillStyle, &muted)
		next := muted.Render(localize.TWithOpts(&i18n.LocalizeConfig{
			MessageID:    "tui.detail.next",
			TemplateData: map[string]string{"Code": nextCode},
		}))
		remaining := text.Foreground(timerColor).Render(localize.TWithOpts(&i18n.LocalizeConfig{
			MessageID:    "tui.status.seconds_left",
			TemplateData: map[string]any{templateSeconds: left},
		}))
		metadata := strings.Join([]string{
			field(
				localize.T("tui.detail.type"),
				strings.ToUpper(string(it.Type)),
			), field(localize.T("tui.detail.period"), fmt.Sprintf("%ds", it.Period)),
			field(localize.T("tui.detail.digits"), it.Digits),
			field(localize.T("tui.detail.algorithm"), it.Algorithm),
		}, "\n")
		shortcut := func(k, desc string) string {
			return accent.Background(panel).Render(k) +
				muted.Render(" ") +
				text.Render(desc)
		}
		sep := muted.Render("   ")
		actions := shortcut("⏎", localize.T("tui.help.copy")) + sep +
			shortcut("n", localize.T("tui.help.next")) + sep +
			shortcut("p", action)
		name = ansi.Wrap(name, inner, "")
		timing := bar + "\n" + spread(next, remaining, inner, muted)
		// Reserve room for all content before adding up to two blank lines per gap.
		compact := strings.Join([]string{name, digits, timing, metadata, actions}, "\n")
		spare := max(0, height-lipgloss.Height(compact))

		const sectionGapDivisor = 3

		gap := min(maxSectionGap, spare/sectionGapDivisor)

		spare -= 3 * gap
		if gap == 2 && spare > 0 {
			digits += "\n"
		}

		if gap == 2 && spare > 1 {
			name = "\n" + name
		}

		sections := []string{name, digits + "\n" + timing, metadata, actions}
		content = strings.Join(sections, strings.Repeat("\n", gap+1))
	}

	if m.toast != "" {
		notice := ansi.Wrap(m.notice(), inner, "")
		content = lipgloss.NewStyle().
			MaxHeight(max(1, height-lipgloss.Height(notice)-1)).
			Render(content) +
			"\n\n" + notice
	}

	return lipgloss.NewStyle().
		Background(panel).
		Padding(0, panePadding).
		Width(paneWidth).
		Height(height).
		MaxHeight(height).
		Render(content)
}

func (m *tuiModel) listHeight(footer string) int {
	return max(1, m.height-m.headerHeight()-3-lipgloss.Height(footer))
}

func (m *tuiModel) scroll() {
	if m.locked {
		return
	}

	height := m.listHeight(m.bottom())
	height -= listHeaderHeight(height)
	earliest := max(0, m.cursor-height+1)
	latest := max(0, len(m.rows)-height)

	m.offset = max(earliest, min(m.offset, m.cursor, latest))
	if m.offset == m.cursor && m.offset > earliest && m.rows[m.offset-1].item == nil {
		m.offset--
	}
}

func (m *tuiModel) bottom() string {
	footer := m.footer()
	if m.width < wideLayoutMinWidth && m.toast != "" {
		return m.notice() + "\n" + footer
	}

	return footer
}

func (m *tuiModel) View() tea.View {
	var content string

	switch {
	case m.width <= 0 || m.height <= 0:
		content = ""
	case m.locked:
		content = m.lockView()
	case m.switching:
		content = m.vaultSwitcherView()
	case m.editing:
		content = m.editView()
	default:
		footer := m.bottom()
		height := m.listHeight(footer)

		var main string
		if m.width >= wideLayoutMinWidth {
			main = lipgloss.JoinHorizontal(
				lipgloss.Top,
				m.list(m.width-paneWidth, height),
				m.detail(height),
			)
		} else {
			main = m.list(m.width, height)
		}

		content = lipgloss.NewStyle().
			MaxWidth(m.width).
			MaxHeight(m.height).
			Render(strings.Join([]string{m.header(), m.searchBox(), main, footer}, "\n"))
	}

	v := tea.NewView(content)
	v.AltScreen = true

	return v
}
