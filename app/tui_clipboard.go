package app

import (
	"errors"
	"io"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
)

func (m *tuiModel) notify(text string) {
	const toastDuration = 2500 * time.Millisecond

	m.copied = nil
	m.toast = text
	m.toastNeutral = false
	m.toastUntil = m.now.Add(toastDuration)
}

func (m *tuiModel) notifyInfo(text string) {
	m.notify(text)
	m.toastNeutral = true
}

func (m *tuiModel) refreshToast() {
	if m.copied != nil {
		m.updateCopiedToast()
		return
	}

	if !m.now.Before(m.toastUntil) {
		m.toast = ""
		m.toastNeutral = false
	}
}

func (m *tuiModel) updateCopiedToast() {
	if m.copied == nil {
		return
	}

	if !m.now.Before(m.copied.expiresAt) {
		m.copied = nil
		m.toast = ""

		return
	}

	msgID := "tui.toast.copied_valid_for"
	left := m.copied.expiresAt.Sub(m.now)

	if !m.copied.validAt.IsZero() && m.now.Before(m.copied.validAt) {
		msgID = "tui.toast.copied_valid_in"
		left = m.copied.validAt.Sub(m.now)
	}

	secs := ceilSeconds(left)
	m.toastNeutral = false
	m.toast = localize.Tf(msgID, map[string]any{
		templateLabel:   m.copied.label,
		templateSeconds: secs,
	})
}

func ceilSeconds(d time.Duration) int {
	return int(max(1, (d+time.Second-1)/time.Second))
}

func generateCode(it *account.Entry, now time.Time, next bool) (string, error) {
	if it.EffectiveType() == account.TypeHOTP {
		entry := *it
		if next {
			entry.Counter++
		}

		return entry.GenerateAt(now)
	}

	if next {
		now = now.Add(time.Duration(it.Period) * time.Second)
	}

	return it.GenerateAt(now)
}

func (m *tuiModel) updateWaitingToast(left time.Duration) {
	secs := ceilSeconds(left)
	m.copied = nil
	m.toastNeutral = true
	m.toast = "◉ " + localize.Tf("tui.toast.waiting_next", map[string]any{templateSeconds: secs})
	m.toastUntil = m.now.Add(left + time.Second)
}

func (m *tuiModel) copySelected(next, quit bool) tea.Cmd {
	if len(m.rows) == 0 {
		return nil
	}

	return m.copyItem(m.rows[m.cursor].item, next, quit)
}

func (m *tuiModel) copyPinned(slot int) tea.Cmd {
	for i := range m.rows {
		if m.rows[i].pinIndex == slot && m.rows[i].item != nil {
			return m.copyItem(m.rows[i].item, false, false)
		}
	}

	return nil
}

func (m *tuiModel) clearPendingCopy() {
	m.pendingCopyAt = time.Time{}
	m.pendingCopyLabel = ""
}

func (m *tuiModel) flushPendingClipboardClear(w io.Writer) {
	if m.pendingClearCode != "" {
		remaining := max(time.Millisecond, m.pendingClearAt.Sub(m.nowFunc()))
		scheduleClearOrWarn(w, m.pendingClearCode, remaining)
	}
}

func (m *tuiModel) handleClearClip(deadline time.Time) {
	code := m.pendingClearCode
	if code == "" || !deadline.Equal(m.pendingClearAt) {
		return
	}

	m.pendingClearCode = ""
	m.pendingClearAt = time.Time{}

	if m.readClip() == code && writeClipboard("") != nil {
		m.notify(localize.T("tui.toast.clipboard_clear_error"))
	}
}

func (m *tuiModel) rowCopyGlyph(label string) string {
	if !m.pendingCopyAt.IsZero() && m.pendingCopyLabel == label {
		return "⧗"
	}

	if m.copied != nil && m.copied.label == label && m.now.Before(m.copied.expiresAt) {
		return "✓"
	}

	return ""
}

func (m *tuiModel) copyItem(it *account.Entry, next, quit bool) tea.Cmd {
	if !next {
		rem, err := validityDelay(it, m.now, m.settings.smartCopy)
		if err != nil {
			m.copyGen++
			m.clearPendingCopy()
			m.notify(err.Error())

			return nil
		}

		if rem > 0 {
			label := it.Label()
			m.copyGen++
			gen := m.copyGen
			m.pendingCopyAt = m.now.Add(rem)
			m.pendingCopyLabel = label
			m.updateWaitingToast(rem)

			return tea.Tick(rem, func(time.Time) tea.Msg {
				return pendingCopyMsg{label: label, gen: gen, quit: quit}
			})
		}
	}

	return m.finishCopy(it, next, quit)
}

func (m *tuiModel) finishCopy(it *account.Entry, next, quit bool) tea.Cmd {
	m.copyGen++
	m.clearPendingCopy()

	code, err := generateCode(it, m.now, next)
	if err != nil {
		m.notify(localize.T("tui.toast.generate_error"))
		return nil
	}

	err = copyCode(m.unlocked, it, code, next)
	if !it.IsTimeBased() && !next && m.unlocked != nil {
		m.accounts = m.unlocked.List()
		m.rebuild(it.Label())
	}

	if err != nil {
		if errors.Is(err, errClipboardWrite) {
			m.notify(localize.T("tui.toast.clipboard_unavailable"))
		} else {
			m.notify(err.Error())
		}

		return nil
	}

	if m.settings.clipboardClear > 0 {
		m.pendingClearCode = code
		m.pendingClearAt = m.now.Add(m.settings.clipboardClear)
	}

	if quit {
		return tea.Quit
	}

	if it.IsTimeBased() {
		rem := otp.RemainingDuration(it.Period, m.now)
		ct := &copiedToast{
			label:     it.Label(),
			expiresAt: m.now.Add(rem),
		}

		if next {
			ct.validAt = m.now.Add(rem)
			ct.expiresAt = ct.validAt.Add(time.Duration(it.Period) * time.Second)
		}

		m.copied = ct
		m.toastUntil = ct.expiresAt
		m.updateCopiedToast()
	} else {
		m.notify(localize.Tf("tui.toast.copied", map[string]any{templateLabel: it.Label()}))
	}

	if m.settings.clipboardClear <= 0 {
		return nil
	}

	deadline := m.pendingClearAt

	return tea.Tick(
		m.settings.clipboardClear,
		func(time.Time) tea.Msg { return clearClipMsg(deadline) },
	)
}
