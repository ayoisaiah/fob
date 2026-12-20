package app

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ayoisaiah/fob/internal/localize"
)

type keyMap struct {
	move, top, bottom, search, copy, copyQuit, next, pin, pinUp, pinDown, edit, qr, vaults, privacy, lock, help, quit key.Binding
	showVaults                                                                                                        bool
}

func binding(label, desc string, names ...string) key.Binding {
	if len(names) == 0 {
		names = []string{label}
	}

	return key.NewBinding(key.WithKeys(names...), key.WithHelp(label, desc))
}

var keys = keyMap{
	move:     binding("↑↓ jk", localize.T("tui.help.move"), "up", "down", "j", "k"),
	top:      binding("gg/home", localize.T("tui.help.top"), "home"),
	bottom:   binding("G/end", localize.T("tui.help.bottom"), "G", "end"),
	search:   binding("/", localize.T("tui.help.search")),
	copy:     binding("⏎", localize.T("tui.help.copy"), "enter", "c"),
	copyQuit: binding("y", localize.T("tui.help.copy_quit"), "y"),
	next:     binding("n", localize.T("tui.help.next")),
	pin:      binding("p", localize.T("tui.help.pin")),
	pinUp:    binding("K", "move pin up", "K", "shift+up"),
	pinDown:  binding("J", "move pin down", "J", "shift+down"),
	lock:     binding("l", localize.T("tui.help.lock")),
	edit:     binding("e", localize.T("tui.help.edit")),
	qr:       binding("Q", "show QR", "Q"),
	vaults:   binding("v", localize.T("tui.help.vaults")),
	privacy:  binding("h", localize.T("tui.help.privacy")),
	help:     binding("?", localize.T("tui.help.help")),
	quit:     binding("q", localize.T("tui.help.quit"), "q", "ctrl+c", keyEsc),
}

func (k *keyMap) ShortHelp() []key.Binding {
	b := []key.Binding{
		k.move,
		k.search,
		k.copy,
		k.copyQuit,
		k.next,
		k.pin,
		k.edit,
	}
	if k.showVaults {
		b = append(b, k.vaults)
	}

	return append(b, k.privacy, k.help, k.quit)
}

func (k *keyMap) FullHelp() [][]key.Binding {
	actions := []key.Binding{
		binding("p", localize.T("tui.help.pin_unpin")),
		binding("J/K", "reorder pin"),
		k.edit,
		k.qr,
	}
	if k.showVaults {
		actions = append(actions, k.vaults)
	}

	actions = append(actions, k.privacy, k.lock)

	return [][]key.Binding{
		{k.move, k.top, k.bottom, binding("1-9", "copy pinned")},
		{k.search, binding("esc", localize.T("tui.help.clear_leave")), k.copy, k.copyQuit, k.next},
		actions,
		{k.help, k.quit, binding("ctrl+c", localize.T("tui.help.quit"))},
	}
}

func newHelp(t *theme) help.Model {
	h := help.New()
	h.ShortSeparator = " · "
	applyHelpTheme(&h, t)

	return h
}

func applyHelpTheme(h *help.Model, t *theme) {
	h.Styles = help.Styles{
		ShortKey:       t.accent,
		ShortDesc:      t.body,
		ShortSeparator: t.dim,
		FullKey:        t.accent,
		FullDesc:       t.body,
		FullSeparator:  t.dim,
	}
}

func (m *tuiModel) footer() string {
	km := keys
	km.showVaults = m.settings.multipleVaults

	if m.help.ShowAll {
		return m.help.View(&km)
	}

	b := km.ShortHelp()
	split := len(b) - 2

	right := m.help.ShortHelpView(b[split:])
	if lipgloss.Width(right) > m.width {
		split, right = len(b), ""
	}

	sep := m.help.Styles.ShortSeparator.Render(m.help.ShortSeparator)

	var (
		lines []string
		line  string
	)

	for i := range split {
		item := m.help.ShortHelpView(b[i : i+1])
		if line != "" && lipgloss.Width(line+sep+item) > m.width {
			lines = append(lines, line)
			line = ""
		}

		if line != "" {
			line += sep
		}

		line += ansi.Wrap(item, m.width, "")
	}

	if right != "" {
		if lipgloss.Width(line)+lipgloss.Width(right)+1 > m.width {
			lines = append(lines, line)
			line = ""
		}

		line = spread(line, right, m.width)
	}

	return strings.Join(append(lines, line), "\n")
}
