package app

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/ayoisaiah/fob/internal/account"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
)

const (
	paneWidth        = 40
	panePadding      = 2
	paneContentWidth = paneWidth - 2*panePadding
)

const (
	urgentCountdownSecs    = 5
	wideLayoutMinWidth     = 100
	fullColumnsMinWidth    = 60
	compactColumnsMinWidth = 40
	minTermWidth           = 30
	minTermHeight          = 8
	wordmarkMinWidth       = 80
	wordmarkMinHeight      = 24
	searchBorderMinHeight  = 16
	listHeaderMinHeight    = 12
	compactIssuerWidth     = 12
	compactTimerWidth      = 12
	compactHeaderTimerPad  = 6
	headerPadding          = 1
	wordmarkOuterLines     = 2
	searchBoxOuterPadding  = 4
	searchBoxBorderHeight  = 3
	searchBoxCompactHeight = 1
	issuerMaxWidth         = 18
	maxListHeaderHeight    = 2
	listDividerPadding     = 2
	maxSectionGap          = 2
	halvesPerCell          = 2
	listInset              = 1
	fullGutterWidth        = 3
	fullIssuerWidth        = 19
	codeColumnWidth        = 10
	nextColumnWidth        = 10
	tooSmallMessage        = "Terminal too small — resize to at least 30×8"
)

type columnID int

const (
	colGutter columnID = iota
	colIssuer
	colAccount
	colCombined
	colCode
	colNext
)

type column struct {
	id       columnID
	width    int
	minWidth int
	priority int
}

// layoutFor returns the columns to display at width, dropping lower-priority columns as space shrinks.
func layoutFor(width int) []column {
	inner := max(1, width-2*listInset)

	switch {
	case width >= fullColumnsMinWidth:
		fixed := fullGutterWidth + fullIssuerWidth + codeColumnWidth + nextColumnWidth

		return []column{
			{id: colGutter, width: fullGutterWidth, minWidth: fullGutterWidth, priority: 0},
			{id: colIssuer, width: fullIssuerWidth, minWidth: compactIssuerWidth, priority: 2},
			{id: colAccount, width: max(1, inner-fixed), minWidth: 1, priority: 1},
			{id: colCode, width: codeColumnWidth, minWidth: codeColumnWidth, priority: 0},
			{id: colNext, width: nextColumnWidth, minWidth: nextColumnWidth, priority: 3},
		}
	case width >= compactColumnsMinWidth:
		fixed := fullGutterWidth + compactIssuerWidth + codeColumnWidth

		return []column{
			{id: colGutter, width: fullGutterWidth, minWidth: fullGutterWidth, priority: 0},
			{id: colIssuer, width: compactIssuerWidth, minWidth: compactIssuerWidth, priority: 2},
			{id: colAccount, width: max(1, inner-fixed), minWidth: 1, priority: 1},
			{id: colCode, width: codeColumnWidth, minWidth: codeColumnWidth, priority: 0},
		}
	default:
		return []column{
			{id: colCombined, width: max(1, inner-codeColumnWidth), minWidth: 1, priority: 1},
			{id: colCode, width: codeColumnWidth, minWidth: codeColumnWidth, priority: 0},
		}
	}
}

func (m *tuiModel) countdown(period int, now time.Time) (int, color.Color) {
	if period == 0 {
		return 0, m.theme.code
	}

	left := otp.RemainingSeconds(period, now)
	if left <= urgentCountdownSecs {
		return left, m.theme.urgent
	}

	return left, m.theme.code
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
	if m.width < wordmarkMinWidth || m.height < wordmarkMinHeight {
		return 1
	}

	return len(wordmark) + wordmarkOuterLines // One blank line above and below the wordmark.
}

func (m *tuiModel) searchBoxHeight() int {
	if m.height < searchBorderMinHeight && !m.searching {
		return searchBoxCompactHeight
	}

	return searchBoxBorderHeight
}

func (m *tuiModel) headerTimer(width int) string {
	if m.sharedPeriod <= 0 {
		return ""
	}

	left, timerColor := m.countdown(m.sharedPeriod, m.now)
	style := m.theme.body.Foreground(timerColor)

	return progress(
		left,
		m.sharedPeriod,
		width,
		&style,
		&m.theme.dim,
	) + style.Render(
		fmt.Sprintf(" %2ds", left),
	)
}

func (m *tuiModel) header() string {
	innerWidth := max(1, m.width-2*headerPadding)
	counts := m.theme.dim.Render(localize.Tf("tui.header.accounts", map[string]any{
		"Total":  len(m.accounts),
		"Pinned": m.pinnedCount(),
	}))
	identity := m.theme.dim.Render(
		localize.T("tui.header.vault") + m.vaultName + " · " + VersionString,
	)
	status := m.theme.dim.Render(m.lockStatus())

	timer := ""
	if m.width < wideLayoutMinWidth {
		timer = m.headerTimer(compactTimerWidth)
		if timer != "" && m.mixedPeriods {
			timer = m.theme.dim.Render(localize.T("tui.header.timer_30s")) + timer
		}
	}

	if m.headerHeight() == 1 {
		prefix := m.theme.text.Render("fob")
		prefixW := lipgloss.Width(prefix)

		if status != "" {
			if timer != "" && lipgloss.Width(status+"  "+timer)+prefixW+2 <= innerWidth {
				timer = status + "  " + timer
			} else if timer == "" && lipgloss.Width(status)+prefixW+2 <= innerWidth {
				timer = status
			}
		}

		if timer != "" && lipgloss.Width(timer)+prefixW+2 > innerWidth {
			timer = ""
		}

		space := max(0, innerWidth-prefixW-lipgloss.Width(timer)-2*headerPadding)
		if m.width >= compactColumnsMinWidth {
			space = max(1, innerWidth-lipgloss.Width(timer)-compactHeaderTimerPad)
		}

		summary := identity + "  " + counts
		if m.toast != "" {
			summary = m.notice()
		} else if lipgloss.Width(summary) > space {
			summary = identity
		}

		left := prefix
		if space > 0 {
			left += "  " + ansi.Truncate(summary, space, "…")
		}

		return lipgloss.NewStyle().Padding(0, headerPadding).MaxWidth(m.width).Render(
			spread(left, timer, innerWidth),
		)
	}

	lines := make([]string, len(wordmark))
	for i, line := range wordmark {
		lines[i] = m.theme.accent.Bold(true).Render(line)
	}

	start := lipgloss.Width(lines[2]) + 3
	lines[1] += strings.Repeat(" ", start-lipgloss.Width(lines[1])) + counts

	if m.toast != "" {
		if timer != "" {
			lines[2] = spread(lines[2], timer, innerWidth)
			timer = ""
		}

		maxNotice := innerWidth - lipgloss.Width(lines[1]) - listDividerPadding
		if maxNotice > 0 {
			lines[1] += "  " + ansi.Truncate(m.notice(), maxNotice, "…")
		}
	}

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
	border := m.theme.border
	count := ""

	if m.searching {
		border = m.theme.accentColor
		n := 0

		for i := range m.rows {
			if m.rows[i].item != nil {
				n++
			}
		}

		count = m.theme.dim.Background(m.theme.panel).
			Render(fmt.Sprintf("%d of %d", n, len(m.accounts)))
	}

	if m.searchBoxHeight() == searchBoxCompactHeight {
		const compactSearchPad = 2

		w := max(1, m.width-compactSearchPad)
		prompt := m.theme.accent.Background(m.theme.panel).Render("/ ") + m.query.View()
		gap := max(0, w-lipgloss.Width(prompt))

		return lipgloss.NewStyle().
			Padding(0, 1).
			Width(m.width).
			MaxWidth(m.width).
			MaxHeight(1).
			Background(m.theme.panel).
			Render(prompt + m.theme.body.Background(m.theme.panel).Render(strings.Repeat(" ", gap)))
	}

	w := max(1, m.width-searchBoxOuterPadding)
	prompt := m.theme.accent.Background(m.theme.panel).Render("/ ") + m.query.View()
	gap := max(0, w-lipgloss.Width(prompt)-lipgloss.Width(count))

	return lipgloss.NewStyle().Padding(0, 1).Width(w + searchBoxOuterPadding).
		Background(m.theme.panel).
		Border(lipgloss.RoundedBorder()).BorderForeground(border).
		Render(prompt + m.theme.body.Background(m.theme.panel).Render(strings.Repeat(" ", gap)) + count)
}

func (m *tuiModel) formatted(it *account.Entry, now time.Time, next bool) string {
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

func (m *tuiModel) rowGutter(
	isSelected bool,
	pinBadge, copyGlyph string,
	rowBg color.Color,
) (string, lipgloss.Style) {
	if copyGlyph != "" {
		style := m.theme.body.Foreground(m.theme.code)
		if isSelected {
			style = style.Background(rowBg)
		}

		return copyGlyph, style
	}

	if isSelected {
		return "▌" + pinBadge, m.theme.accent.Background(rowBg)
	}

	if pinBadge != "" {
		return " " + pinBadge, m.theme.dim
	}

	return "", m.theme.accent
}

func (m *tuiModel) columns(width, index int) string {
	cols := layoutFor(width)
	match := m.theme.warn
	rowBg := m.theme.selected
	isSelected := index >= 0 && index == m.cursor

	const maxPinShortcut = 9

	var (
		gutterVal, issuerVal, accountVal, combinedVal, codeVal, nextVal string
		copyGlyph                                                       string
		issuerMatches, accountMatches                                   []int
		timerColor                                                      color.Color
		gutterStyle                                                     = m.theme.accent
		issuerStyle, accountStyle, combinedStyle, codeStyle, nextStyle  = m.theme.dim, m.theme.dim, m.theme.dim, m.theme.dim, m.theme.dim
	)

	if index < 0 {
		issuerVal = localize.T("tui.columns.issuer")
		accountVal = localize.T("tui.columns.account")
		combinedVal = localize.T("tui.columns.account")
		codeVal = localize.T("tui.columns.code")
		nextVal = localize.T("tui.columns.next")
	} else {
		r := m.rows[index]
		it := r.item
		_, tc := m.countdown(it.Period, m.now)
		timerColor = tc

		issuerStyle, accountStyle, combinedStyle = m.theme.body, m.theme.body, m.theme.body
		codeStyle = m.theme.text.Foreground(timerColor)
		nextStyle = m.theme.dim

		if r.showIssuer || m.searching || index == m.offset {
			issuerVal = it.Issuer
		}

		accountVal = it.Account
		combinedVal = it.Label()
		issuerMatches, accountMatches = r.issuerMatches, r.accountMatches

		if m.shouldMaskCode(index) {
			mask := maskedCode(it.Digits)
			codeVal, nextVal = mask, mask
		} else {
			codeVal = m.formatted(it, m.now, false)
			nextVal = m.formatted(it, m.now, true)
		}

		pinBadge := ""
		if !m.searching && r.pinIndex >= 1 && r.pinIndex <= maxPinShortcut {
			pinBadge = fmt.Sprintf("%d", r.pinIndex)
		}

		copyGlyph = m.rowCopyGlyph(it.Label())
		gutterVal, gutterStyle = m.rowGutter(isSelected, pinBadge, copyGlyph, rowBg)

		if isSelected {
			match = match.Background(rowBg)
			issuerStyle = issuerStyle.Background(rowBg)
			accountStyle = accountStyle.Background(rowBg)
			combinedStyle = combinedStyle.Background(rowBg)
			codeStyle = codeStyle.Background(rowBg)
			nextStyle = nextStyle.Background(rowBg)
		}
	}

	var line strings.Builder

	for _, col := range cols {
		var (
			val   string
			style lipgloss.Style
			pos   []int
		)

		switch col.id {
		case colGutter:
			val, style = gutterVal, gutterStyle
		case colIssuer:
			val, style, pos = issuerVal, issuerStyle, issuerMatches
			if index >= 0 {
				iconPart := m.icon(val, &style)
				maxText := max(0, min(issuerMaxWidth, col.width-1)-lipgloss.Width(iconPart))
				textPart := ansi.Truncate(val, maxText, "")

				if len(pos) > 0 {
					textPart = lipgloss.StyleRunes(textPart, pos, match, style)
				} else {
					textPart = style.Render(textPart)
				}

				cell := iconPart + textPart
				line.WriteString(cell)

				if pad := max(0, col.width-lipgloss.Width(cell)); pad > 0 {
					line.WriteString(style.Render(strings.Repeat(" ", pad)))
				}

				continue
			}

			val = ansi.Truncate(val, min(issuerMaxWidth, col.width-1), "")
		case colAccount:
			val, style, pos = accountVal, accountStyle, accountMatches
			if len(pos) > 0 {
				val = lipgloss.StyleRunes(val, pos, match, style)
			}

			val = ansi.Truncate(val, max(1, col.width-1), "…")
		case colCombined:
			val, style = combinedVal, combinedStyle

			prefix := " "

			if copyGlyph != "" {
				prefixStyle := m.theme.body.Foreground(m.theme.code)
				if isSelected {
					prefixStyle = prefixStyle.Background(rowBg)
				}

				prefix = prefixStyle.Render(copyGlyph)
			} else if isSelected {
				prefix = m.theme.accent.Background(rowBg).Render("▌")
			}

			const combinedPrefixAndGap = 2

			textPart := ansi.Truncate(val, max(1, col.width-combinedPrefixAndGap), "…")

			cell := prefix + style.Render(textPart)
			if isSelected || copyGlyph != "" {
				line.WriteString(cell)
			} else {
				line.WriteString(style.Render(prefix + textPart))
			}

			if pad := max(0, col.width-lipgloss.Width(cell)); pad > 0 {
				line.WriteString(style.Render(strings.Repeat(" ", pad)))
			}

			continue
		case colCode:
			val, style = codeVal, codeStyle
		case colNext:
			val, style = nextVal, nextStyle
		}

		line.WriteString(style.Width(col.width).MaxWidth(col.width).MaxHeight(1).Render(val))
	}

	return gutterStyle.Padding(0, listInset).MaxWidth(width).Render(line.String())
}

// Reserve at least one line for the selection on very short terminals.
func listHeaderHeight(height int) int {
	return min(maxListHeaderHeight, max(0, height-1))
}

func (m *tuiModel) effectiveListHeaderHeight(height int) int {
	if m.height < listHeaderMinHeight {
		return 0
	}

	return listHeaderHeight(height)
}

func (m *tuiModel) list(width, height int) string {
	divider := lipgloss.NewStyle().
		Foreground(m.theme.border).
		Render(strings.Repeat("─", max(0, width-listDividerPadding)))
	divider = " " + divider

	lines := []string{m.columns(width, -1), divider}[:m.effectiveListHeaderHeight(height)]
	if len(m.rows) == 0 {
		message := localize.Tf("tui.status.no_authenticators", map[string]any{
			"Cmd": enrollmentCommand(m.vaultName),
		})
		if m.searching {
			message = localize.Tf("tui.status.no_match", map[string]any{
				"Query": fmt.Sprintf("%q", m.query.Value()),
			})
		}

		lines = append(lines, m.theme.body.Width(width).Render(message))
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

		lines = append(lines, m.theme.dim.Render("   "+label))
	}

	return lipgloss.NewStyle().
		Width(width).
		Height(height).
		MaxHeight(height).
		Render(strings.Join(lines, "\n"))
}

func (m *tuiModel) notice() string {
	style := m.theme.body.Foreground(m.theme.urgent)
	switch {
	case strings.HasPrefix(m.toast, "✓"):
		style = m.theme.body.Foreground(m.theme.code)
	case m.toastNeutral:
		style = m.theme.body
	}

	return style.Render(m.toast)
}

func (m *tuiModel) detail(height int) string {
	const inner = paneContentWidth

	title := m.theme.text.Background(m.theme.panel)
	text := m.theme.body.Background(m.theme.panel)
	muted := m.theme.dim.Background(m.theme.panel)

	var content string

	if len(m.rows) > 0 {
		it := m.rows[m.cursor].item
		left, timerColor := m.countdown(it.Period, m.now)
		field := func(label string, value any) string {
			return muted.Render(fmt.Sprintf("%-14s", label)) + text.Render(fmt.Sprint(value))
		}

		name := title.Render(it.Issuer)
		if it.Account != "" {
			name = text.Render(it.Issuer) + "\n" + title.Render(it.Account)
		}

		name = m.icon(it.Issuer, &text) + name

		currentCode, nextCode := maskedCode(it.Digits), maskedCode(it.Digits)
		if !m.shouldMaskCode(m.cursor) {
			currentCode, nextCode = m.formatted(it, m.now, false), m.formatted(it, m.now, true)
		}

		code := largeCode(currentCode)
		digits := title.Foreground(timerColor).Width(inner).Align(lipgloss.Center).Render(code)
		timing := muted.Render(localize.Tf("tui.detail.next", map[string]any{"Code": nextCode}))

		var interval string

		if it.IsTimeBased() {
			fillStyle := text.Foreground(timerColor)
			bar := progress(left, it.Period, inner, &fillStyle, &muted)
			remaining := text.Foreground(timerColor).
				Render(localize.Tf("tui.status.seconds_left", map[string]any{templateSeconds: left}))
			timing = bar + "\n" + spread(timing, remaining, inner, muted)
			interval = field(localize.T("tui.detail.period"), fmt.Sprintf("%ds", it.Period))
		} else {
			interval = field(localize.T("tui.detail.counter"), it.Counter)
		}

		metadata := strings.Join([]string{
			field(localize.T("tui.detail.type"), strings.ToUpper(string(it.EffectiveType()))),
			interval,
			field(localize.T("tui.detail.digits"), it.Digits),
			field(localize.T("tui.detail.algorithm"), it.Algorithm),
		}, "\n")
		shortcut := func(k, desc string) string {
			return m.theme.accent.Background(m.theme.panel).Render(k) +
				muted.Render(" ") +
				text.Render(desc)
		}
		sep := muted.Render("   ")
		actions := shortcut("⏎", localize.T("tui.help.copy")) + sep +
			shortcut("n", localize.T("tui.help.next")) + sep +
			shortcut("y", localize.T("tui.help.copy_quit"))
		name = ansi.Wrap(name, inner, "")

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

	return lipgloss.NewStyle().
		Background(m.theme.panel).
		Padding(0, panePadding).
		Width(paneWidth).
		Height(height).
		MaxHeight(height).
		Render(content)
}

func (m *tuiModel) listHeight(footer string) int {
	return max(1, m.height-m.headerHeight()-m.searchBoxHeight()-lipgloss.Height(footer))
}

func clampOffset(offset, cursor, count, height int) int {
	earliest := max(0, cursor-height+1)
	latest := max(0, count-height)

	return max(earliest, min(offset, cursor, latest))
}

func (m *tuiModel) scroll() {
	if m.screen == screenLocked {
		return
	}

	height := m.listHeight(m.footer())
	height -= m.effectiveListHeaderHeight(height)
	earliest := max(0, m.cursor-height+1)

	m.offset = clampOffset(m.offset, m.cursor, len(m.rows), height)
	if m.offset == m.cursor && m.offset > earliest && m.rows[m.offset-1].item == nil {
		m.offset--
	}
}

func (m *tuiModel) tooSmallView() string {
	msg := ansi.Wrap(tooSmallMessage, max(1, m.width), "")

	return lipgloss.NewStyle().
		MaxWidth(m.width).
		MaxHeight(m.height).
		Render(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, msg))
}

const (
	cardBorderPad = 4
	cardPadX      = 2
)

func (t *theme) shortcut(k, desc string) string {
	return t.accent.Background(t.panel).Render(k) + " " + t.body.Background(t.panel).Render(desc)
}

func (m *tuiModel) dialog(rows []string, width int, border color.Color) string {
	style := lipgloss.NewStyle().
		Background(m.theme.panel).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Width(width)
	render := func(padY int) string { return style.Padding(padY, cardPadX).Render(strings.Join(rows, "\n")) }
	// Count wrapped lines before dropping padding and optional blank rows.
	card := render(1)
	if lipgloss.Height(card) > m.height {
		card = render(0)
	}

	if lipgloss.Height(card) > m.height {
		rows = slices.DeleteFunc(rows, func(row string) bool { return row == "" })
		card = render(0)
	}

	if lipgloss.Height(card) > m.height {
		return m.tooSmallView()
	}

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
}

func (m *tuiModel) View() tea.View {
	var content string

	switch {
	case m.width <= 0 || m.height <= 0:
		content = ""
	case m.width < minTermWidth || m.height < minTermHeight:
		content = m.tooSmallView()
	case m.screen == screenLocked:
		content = m.lockView()
	case m.screen == screenSwitcher:
		content = m.vaultSwitcherView()
	case m.screen == screenEdit:
		content = m.editView()
	case m.screen == screenDelete:
		content = m.deleteView()
	case m.screen == screenQR:
		content = m.qrView()
	default:
		footer := m.footer()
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
