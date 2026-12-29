package app

import (
	"slices"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/ayoisaiah/fob/internal/localize"
)

func (m *tuiModel) rowSelectable(i int) bool {
	return m.rows[i].item != nil
}

func (m *tuiModel) rebuild(keep string) {
	m.rows = buildRows(m.accounts, m.query.Value())

	m.cursor = 0
	for i := range m.rows {
		if m.rows[i].item != nil && (keep == "" || m.rows[i].item.Label() == keep) {
			m.cursor = i
			break
		}
	}
}

func (m *tuiModel) move(step int) {
	m.step(len(m.rows), step, m.rowSelectable)
}

func (m *tuiModel) jump(top bool) {
	m.searchList.jump(len(m.rows), top, m.rowSelectable)
}

func (m *tuiModel) listKey(msg tea.KeyPressMsg) tea.Cmd {
	wasPendingG := m.pendingG
	m.pendingG = false

	m.lastActivity = m.now

	switch {
	case msg.String() == keyUp:
		m.move(-1)
	case msg.String() == keyDown:
		m.move(1)
	case msg.String() == keyEnter:
		return m.copySelected(false, false)
	case m.searching:
		if msg.String() == keyEsc {
			m.handleSearchEsc(func() { m.rebuild("") })
			return nil
		}

		return m.input(msg)
	case wasPendingG && msg.String() == "g":
		m.jump(true)
	case msg.String() == "g":
		m.pendingG = true
	case key.Matches(msg, keys.top):
		m.jump(true)
	case key.Matches(msg, keys.bottom):
		m.jump(false)
	case key.Matches(msg, keys.lock):
		m.lock()
	case key.Matches(msg, keys.quit):
		return tea.Quit
	case key.Matches(msg, keys.search):
		return m.focusSearch()
	case key.Matches(msg, keys.move):
		if msg.String() == "k" {
			m.move(-1)
		} else {
			m.move(1)
		}
	case key.Matches(msg, keys.copy):
		return m.copySelected(false, false)
	case key.Matches(msg, keys.copyQuit):
		return m.copySelected(false, true)
	case key.Matches(msg, keys.next):
		return m.copySelected(true, false)
	default:
		return m.handleActionKey(msg)
	}

	return nil
}

func (m *tuiModel) handleActionKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, keys.pin):
		m.togglePin()
	case key.Matches(msg, keys.pinUp):
		m.movePin(-1)
	case key.Matches(msg, keys.pinDown):
		m.movePin(1)
	case key.Matches(msg, keys.vaults):
		return m.openVaultSwitcher()
	case key.Matches(msg, keys.privacy):
		m.cyclePrivacy()
	case key.Matches(msg, keys.help):
		m.help.ShowAll = !m.help.ShowAll
	case key.Matches(msg, keys.add):
		return m.startAdd()
	case key.Matches(msg, keys.edit):
		return m.startEdit()
	case key.Matches(msg, keys.del):
		return m.startDelete()
	case key.Matches(msg, keys.qr):
		return m.openQR()
	default:
		return m.handlePinShortcut(msg.String())
	}

	return nil
}

func (m *tuiModel) handlePinShortcut(s string) tea.Cmd {
	if len(s) == 1 && s[0] >= '1' && s[0] <= '9' {
		return m.copyPinned(int(s[0] - '0'))
	}

	return nil
}

func (m *tuiModel) input(msg tea.Msg) tea.Cmd {
	return m.updateQuery(msg, func() { m.rebuild("") })
}

func (m *tuiModel) shouldMaskCode(index int) bool {
	switch m.settings.privacy {
	case privacySelectedOnly:
		return index != m.cursor
	case privacyHideAll:
		return true
	case privacyOff:
		return false
	}

	return false
}

func (m *tuiModel) cyclePrivacy() {
	switch m.settings.privacy {
	case privacyOff:
		m.settings.privacy = privacySelectedOnly
		m.notifyInfo(localize.T("tui.toast.privacy_selected"))
	case privacySelectedOnly:
		m.settings.privacy = privacyHideAll
		m.notifyInfo(localize.T("tui.toast.privacy_hidden"))
	case privacyHideAll:
		m.settings.privacy = privacyOff
		m.notifyInfo(localize.T("tui.toast.privacy_off"))
	}
}

func (m *tuiModel) pinnedLabels() []string {
	var labels []string

	for i := range m.rows {
		if m.rows[i].pinIndex > 0 && m.rows[i].item != nil {
			labels = append(labels, m.rows[i].item.Label())
		}
	}

	return labels
}

func (m *tuiModel) pinnedCount() int {
	n := 0

	for i := range m.accounts {
		if m.accounts[i].IsPinned() {
			n++
		}
	}

	return n
}

func (m *tuiModel) togglePin() {
	if len(m.rows) == 0 || m.rows[m.cursor].item == nil {
		return
	}

	label := m.rows[m.cursor].item.Label()
	pin := !m.rows[m.cursor].item.IsPinned()

	labels := m.pinnedLabels()
	if pin {
		labels = append(labels, label)
	} else {
		labels = slices.DeleteFunc(labels, func(l string) bool { return l == label })
	}

	if m.unlocked != nil && m.unlocked.SetPins(labels) != nil {
		m.notify(localize.T("tui.toast.pin_error"))
		return
	}

	m.applyPinOrder(labels)
	m.rebuild(label)
}

func (m *tuiModel) applyPinOrder(labels []string) {
	orders := make(map[string]int, len(labels))
	for i, l := range labels {
		orders[l] = i + 1
	}

	for i := range m.accounts {
		order := orders[m.accounts[i].Label()]
		m.accounts[i].PinOrder = order
	}
}

func (m *tuiModel) movePin(delta int) {
	if len(m.rows) == 0 || m.rows[m.cursor].item == nil || m.rows[m.cursor].pinIndex == 0 {
		return
	}

	var labels []string

	curIdx := -1

	for i := range m.rows {
		if m.rows[i].pinIndex == 0 || m.rows[i].item == nil {
			continue
		}

		if i == m.cursor {
			curIdx = len(labels)
		}

		labels = append(labels, m.rows[i].item.Label())
	}

	target := curIdx + delta
	if curIdx < 0 || target < 0 || target >= len(labels) {
		return
	}

	labels[curIdx], labels[target] = labels[target], labels[curIdx]

	if m.unlocked != nil && m.unlocked.SetPins(labels) != nil {
		m.notify(localize.T("tui.toast.pin_error"))
		return
	}

	m.applyPinOrder(labels)
	m.rebuild(labels[target])
}
