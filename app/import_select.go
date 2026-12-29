package app

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ayoisaiah/fob/internal/account"
)

type importSelectItem struct {
	sortLabel string
	index     int
	rank      int
}

type importSelectModel struct {
	theme        theme
	themeMode    string
	title        string
	confirmLabel string
	selected     []bool
	entries      []account.Entry
	filtered     []importSelectItem
	query        textinput.Model
	cursor       int
	offset       int
	width        int
	height       int
	searching    bool
	confirmed    bool
}

func newAccountSelectModel(
	entries []account.Entry,
	title, confirmLabel string,
	selectAll bool,
	themeMode string,
) *importSelectModel {
	t := newTheme(resolveIsDark(themeMode, os.Stdin, os.Stdout))

	q := newPanelInput("filter issuer or account", &t)
	sel := make([]bool, len(entries))

	if selectAll {
		for i := range entries {
			sel[i] = true
		}
	}

	m := &importSelectModel{
		entries:      entries,
		selected:     sel,
		query:        q,
		title:        title,
		confirmLabel: confirmLabel,
		theme:        t,
		themeMode:    themeMode,
		width:        defaultTermWidth,
		height:       defaultTermHeight,
	}
	m.rebuild()

	return m
}

func (m *importSelectModel) Init() tea.Cmd {
	if themeIsAuto(m.themeMode) {
		return tea.RequestBackgroundColor
	}

	return nil
}

func (m *importSelectModel) rebuild() {
	fullQuery, terms := prepareQuery(m.query.Value())

	m.filtered = m.filtered[:0]

	for i := range m.entries {
		r, ok := matchItem(&m.entries[i], fullQuery, terms)
		if !ok {
			continue
		}

		m.filtered = append(m.filtered, importSelectItem{
			sortLabel: strings.ToLower(m.entries[i].Label()),
			index:     i,
			rank:      r.rank,
		})
	}

	slices.SortFunc(m.filtered, func(a, b importSelectItem) int {
		return cmp.Or(
			cmp.Compare(a.rank, b.rank),
			strings.Compare(a.sortLabel, b.sortLabel),
			cmp.Compare(a.index, b.index),
		)
	})

	if m.cursor >= len(m.filtered) {
		m.cursor = max(0, len(m.filtered)-1)
	}

	m.scroll()
}

func (m *importSelectModel) selectedCount() int {
	n := 0

	for _, ok := range m.selected {
		if ok {
			n++
		}
	}

	return n
}

func (m *importSelectModel) selection() (selected []account.Entry, cancelled bool) {
	// Bubble Tea can exit without a key press, leaving every default selection intact.
	if !m.confirmed {
		return nil, true
	}

	for i := range m.entries {
		if m.selected[i] {
			selected = append(selected, m.entries[i])
		}
	}

	return selected, false
}

func (m *importSelectModel) toggleAllVisible() {
	if len(m.filtered) == 0 {
		return
	}

	allSelected := true

	for i := range m.filtered {
		if !m.selected[m.filtered[i].index] {
			allSelected = false
			break
		}
	}

	for i := range m.filtered {
		m.selected[m.filtered[i].index] = !allSelected
	}
}

func (m *importSelectModel) listHeight() int {
	const chromeLines = 6 // header (2) + search (3) + footer (1)
	return max(1, m.height-chromeLines)
}

func (m *importSelectModel) scroll() {
	m.offset = clampOffset(m.offset, m.cursor, len(m.filtered), m.listHeight())
}

//nolint:ireturn // Implements tea.Model.
func (m *importSelectModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.query.SetWidth(max(1, m.width-searchInputPadding))
		m.query.SetCursor(m.query.Position())
		m.scroll()

		return m, nil
	case tea.BackgroundColorMsg:
		if themeIsAuto(m.themeMode) {
			m.theme = newTheme(msg.IsDark())
			applyPanelInputTheme(&m.query, &m.theme)
		}

		return m, nil
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	default:
		if m.searching {
			return m.updateQuery(msg)
		}
	}

	return m, nil
}

//nolint:ireturn // Implements tea.Model.
func (m *importSelectModel) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	s := msg.String()
	if s == keyCtrlC {
		return m, tea.Quit
	}

	switch s {
	case keyUp:
		m.move(-1)
		return m, nil
	case keyDown:
		m.move(1)
		return m, nil
	case keyEnter:
		m.confirmed = true
		return m, tea.Quit
	}

	if m.searching {
		if s == keyEsc {
			if m.query.Value() != "" {
				m.query.Reset()
				m.rebuild()
			} else {
				m.searching = false
				m.query.Blur()
			}

			return m, nil
		}

		return m.updateQuery(msg)
	}

	switch s {
	case keyEsc, "q":
		return m, tea.Quit
	case "k":
		m.move(-1)
	case "j":
		m.move(1)
	case "/":
		m.searching = true
		return m, m.query.Focus()
	case "space", " ":
		if len(m.filtered) > 0 {
			idx := m.filtered[m.cursor].index
			m.selected[idx] = !m.selected[idx]
		}
	case "a":
		m.toggleAllVisible()
	}

	return m, nil
}

func (m *importSelectModel) move(step int) {
	if len(m.filtered) == 0 {
		return
	}

	m.cursor = max(0, min(len(m.filtered)-1, m.cursor+step))
	m.scroll()
}

//nolint:ireturn // Implements tea.Model.
func (m *importSelectModel) updateQuery(msg tea.Msg) (tea.Model, tea.Cmd) {
	before := m.query.Value()

	var cmd tea.Cmd

	m.query, cmd = m.query.Update(msg)
	if m.query.Value() != before {
		m.rebuild()
	}

	return m, cmd
}

func (m *importSelectModel) View() tea.View {
	if m.width <= 0 || m.height <= 0 {
		return tea.NewView("")
	}

	t := m.theme
	title := t.text.Render(m.title)
	count := t.dim.Render(fmt.Sprintf("%d of %d selected", m.selectedCount(), len(m.entries)))
	header := lipgloss.NewStyle().
		Padding(0, headerPadding).
		MaxWidth(m.width).
		Render(spread(title, count, max(1, m.width-2*headerPadding)))

	border := t.border
	if m.searching {
		border = t.accentColor
	}

	filterCount := t.dim.Background(t.panel).
		Render(fmt.Sprintf("%d of %d", len(m.filtered), len(m.entries)))
	searchW := max(1, m.width-searchBoxOuterPadding)
	prompt := t.accent.Background(t.panel).Render("/ ") + m.query.View()
	searchGap := max(0, searchW-lipgloss.Width(prompt)-lipgloss.Width(filterCount))
	searchBox := lipgloss.NewStyle().
		Padding(0, 1).
		Width(searchW + searchBoxOuterPadding).
		Background(t.panel).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Render(prompt + t.body.Background(t.panel).Render(strings.Repeat(" ", searchGap)) + filterCount)

	h := m.listHeight()
	lines := make([]string, 0, h)

	if len(m.filtered) == 0 {
		lines = append(lines, t.dim.Padding(0, 1).Render(
			fmt.Sprintf("No accounts match %q.", m.query.Value()),
		))
	}

	for i := m.offset; i < len(m.filtered) && len(lines) < h; i++ {
		it := m.filtered[i]
		mark := "[ ]"

		markStyle := t.dim

		if m.selected[it.index] {
			mark = "[x]"
			markStyle = t.accent
		}

		prefix := "  "
		labelStyle := t.body

		if i == m.cursor {
			prefix = t.accent.Background(t.selected).Render("▌ ")
			markStyle = markStyle.Background(t.selected)
			labelStyle = t.text.Background(t.selected)
		}

		const labelPad = 8

		label := ansi.Truncate(m.entries[it.index].Label(), max(1, m.width-labelPad), "…")

		row := prefix + markStyle.Render(mark) + labelStyle.Render(" "+label)
		if i == m.cursor {
			row = labelStyle.Width(m.width).Render(row)
		}

		lines = append(lines, row)
	}

	list := lipgloss.NewStyle().
		Width(m.width).
		Height(h).
		MaxHeight(h).
		Render(strings.Join(lines, "\n"))

	shortcut := func(k, desc string) string {
		return t.accent.Render(k) + " " + t.body.Render(desc)
	}
	sep := t.dim.Render(" · ")
	footer := ansi.Truncate(
		shortcut("↑↓/jk", "move")+sep+
			shortcut("/", "search")+sep+
			shortcut("space", "toggle")+sep+
			shortcut("a", "toggle all")+sep+
			shortcut("⏎", m.confirmLabel)+sep+
			shortcut("esc", "cancel"),
		max(1, m.width),
		"…",
	)

	content := lipgloss.NewStyle().
		MaxWidth(m.width).
		MaxHeight(m.height).
		Render(strings.Join([]string{header, searchBox, list, footer}, "\n"))

	v := tea.NewView(content)
	v.AltScreen = true

	return v
}

func selectEntries(
	entries []account.Entry,
	title, confirmLabel string,
	selectAll bool,
	themeMode string,
) (selected []account.Entry, cancelled bool, err error) {
	if !isTerminal(os.Stdin) {
		return nil, false, errInteractiveSelectTTY
	}

	m := newAccountSelectModel(entries, title, confirmLabel, selectAll, themeMode)

	if _, err := tea.NewProgram(m).Run(); err != nil {
		return nil, false, err
	}

	selected, cancelled = m.selection()

	return selected, cancelled, nil
}
