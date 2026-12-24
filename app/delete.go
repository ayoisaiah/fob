package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
)

type deleteState struct {
	label string
	err   string
}

func (m *tuiModel) startDelete() tea.Cmd {
	if len(m.rows) == 0 || m.rows[m.cursor].item == nil {
		return nil
	}

	m.screen = screenDelete
	m.confirmDelete = &deleteState{label: m.rows[m.cursor].item.Label()}

	return nil
}

func (m *tuiModel) adjacentLabelAfterDelete(label string) string {
	for i := m.cursor + 1; i < len(m.rows); i++ {
		if m.rows[i].item != nil && m.rows[i].item.Label() != label {
			return m.rows[i].item.Label()
		}
	}

	for i := m.cursor - 1; i >= 0; i-- {
		if m.rows[i].item != nil && m.rows[i].item.Label() != label {
			return m.rows[i].item.Label()
		}
	}

	return ""
}

func (m *tuiModel) deleteKey(msg tea.KeyPressMsg) tea.Cmd {
	del := m.confirmDelete
	if del == nil {
		m.screen = screenList
		return nil
	}

	switch msg.String() {
	case keyEsc, "n", "q":
		m.screen = screenList
		m.confirmDelete = nil
	case "y", keyEnter:
		if m.unlocked == nil {
			del.err = vault.ErrItemNotFound.Error()
			return nil
		}

		if err := m.unlocked.Remove(del.label); err != nil {
			del.err = err.Error()
			return nil
		}

		keep := m.adjacentLabelAfterDelete(del.label)
		m.finishAccountChange(keep, "✓ Removed "+del.label)
	}

	return nil
}

func (m *tuiModel) deleteView() string {
	del := m.confirmDelete
	if del == nil {
		return ""
	}

	t := m.theme
	cardWidth := min(editCardWidth, max(1, m.width-cardBorderPad))

	shortcut := t.shortcut
	sep := t.dim.Background(t.panel).Render(" · ")

	rows := []string{
		t.text.Background(t.panel).Render("Remove authenticator '" + del.label + "'?"),
		t.dim.Background(t.panel).Render("This cannot be undone."),
		"",
		shortcut("y/⏎", "delete") + sep + shortcut("esc/n", localize.T("tui.edit.cancel")),
	}

	if del.err != "" {
		rows = append(rows, "", t.body.Background(t.panel).Foreground(t.urgent).Render(del.err))
	}

	return m.dialog(rows, cardWidth, t.urgent)
}
