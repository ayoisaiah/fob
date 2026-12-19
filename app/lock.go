package app

import (
	"errors"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/nicksnyder/go-i18n/v2/i18n"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
)

func (m *tuiModel) idleTime() time.Duration {
	// Some platforms pause the monotonic clock during system sleep.
	return max(m.now.Sub(m.lastActivity), m.now.Round(0).Sub(m.lastActivity.Round(0)))
}

func (m *tuiModel) lockStatus() string {
	if m.autoLock <= 0 {
		return ""
	}

	// Align to whole seconds so sub-second tick jitter does not skip or repeat counts.
	idle := max(0, m.now.Round(time.Second).Sub(m.lastActivity.Round(time.Second)))

	left := max(0, m.autoLock-idle)
	if left >= time.Minute {
		return localize.TWithOpts(&i18n.LocalizeConfig{
			MessageID:    "tui.lock.status_min",
			TemplateData: map[string]any{"Minutes": int((left + time.Minute - 1) / time.Minute)},
		})
	}

	return localize.TWithOpts(&i18n.LocalizeConfig{
		MessageID: "tui.lock.status_sec",
		TemplateData: map[string]any{
			templateSeconds: int(max(1, (left+time.Second-1)/time.Second)),
		},
	})
}

func (m *tuiModel) lock() {
	if m.unlocked != nil {
		m.unlocked.Lock()
	}

	clear(m.accounts)

	password := textinput.New()
	password.Prompt = localize.T("tui.lock.password_prompt")
	password.EchoMode = textinput.EchoPassword
	password.EchoCharacter = '•'
	styles := password.Styles()
	styles.Cursor.Blink = false
	password.SetStyles(styles)
	password.SetWidth(passwordWidth(m.width))
	password.Focus()
	// Only carry non-sensitive settings and the pending clipboard handler.
	*m = tuiModel{
		locked: true, password: password, vaultName: m.vaultName, vaultPath: m.vaultPath,
		width: m.width, height: m.height, icons: m.icons, autoLock: m.autoLock,
		clipboardClear: m.clipboardClear, now: m.now, nowFunc: m.nowFunc, readClip: m.readClip,
	}
}

func passwordWidth(width int) int {
	const (
		maxPasswordWidth     = 32
		passwordWidthPadding = 12
	)

	return max(1, min(maxPasswordWidth, width-passwordWidthPadding))
}

func (m *tuiModel) lockedKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case keyCtrlC, keyEsc:
		return tea.Quit
	case keyEnter:
		if m.password.Value() == "" {
			return nil
		}

		v, err := vault.OpenExisting(m.vaultPath, m.password.Value())
		m.password.Reset()

		if err != nil {
			m.unlockError = localize.T("tui.lock.open_error")
			if errors.Is(err, vault.ErrUnlockFailed) {
				m.unlockError = localize.T("tui.lock.auth_error")
			}

			return nil
		}

		next := newTUIAt(v.List(), m.nowFunc)
		next.unlocked = v
		next.vaultName, next.vaultPath = m.vaultName, m.vaultPath
		next.autoLock, next.clipboardClear, next.icons, next.readClip = m.autoLock, m.clipboardClear, m.icons, m.readClip
		next.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
		*m = *next
	default:
		m.unlockError = ""
		// Consume password pastes here so a late paste cannot reach search.
		if k.String() == "ctrl+v" {
			m.password, _ = m.password.Update(textinput.Paste())
			return nil
		}

		var cmd tea.Cmd

		m.password, cmd = m.password.Update(k)

		return cmd
	}

	return nil
}

func (m *tuiModel) lockView() string {
	prompt := primary.Render(
		localize.TWithOpts(&i18n.LocalizeConfig{
			MessageID:    "tui.lock.title",
			TemplateData: map[string]string{templateVault: m.vaultName},
		}),
	) + "\n\n" + m.password.View() + "\n\n" + dim.Render(
		localize.T("tui.lock.hint"),
	)
	if m.unlockError != "" {
		prompt += "\n" + body.Foreground(red).Render(m.unlockError)
	}

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, prompt)
}
