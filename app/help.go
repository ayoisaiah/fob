package app

import (
	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/lipgloss"
)

type keyMap struct{ move, search, copy, next, pin, add, edit, lock, help, quit key.Binding }

func binding(label, desc string, names ...string) key.Binding {
	if len(names) == 0 {
		names = []string{label}
	}

	return key.NewBinding(key.WithKeys(names...), key.WithHelp(label, desc))
}

var keys = keyMap{
	move:   binding("↑↓ jk", "move", "up", "down", "j", "k"),
	search: binding("/", "search"), copy: binding("⏎", "copy", "enter", "c"),
	next: binding("n", "copy next"), pin: binding("p", "pin"), add: binding("a", "add"),
	lock: binding(
		"l",
		"lock",
	), edit: binding("e", "edit"), help: binding("?", "help"), quit: binding("q", "quit", "q", "ctrl+c"),
}

func (k *keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.move, k.search, k.copy, k.next, k.pin, k.add, k.edit, k.help, k.quit}
}

func (k *keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.move, k.search, binding("esc", "clear / leave")},
		{k.copy, k.next, binding("p", "pin/unpin")},
		{k.add, k.edit, k.lock},
		{k.help, k.quit, binding("ctrl+c", "quit")},
	}
}

func newHelp() help.Model {
	h := help.New()
	h.ShortSeparator = " · "
	h.Styles = help.Styles{
		ShortKey:       accent,
		ShortDesc:      body,
		ShortSeparator: dim,
		FullKey:        accent,
		FullDesc:       body,
		FullSeparator:  dim,
	}

	return h
}

func (m *tuiModel) footer() string {
	if m.help.ShowAll {
		return m.help.View(&keys)
	}

	b := keys.ShortHelp()
	split := len(b) - 2

	left, right := m.help.ShortHelpView(b[:split]), m.help.ShortHelpView(b[split:])
	if lipgloss.Width(left)+lipgloss.Width(right)+1 > m.width {
		return left + "\n" + spread("", right, m.width)
	}

	return spread(left, right, m.width)
}
