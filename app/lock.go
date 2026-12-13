package app

import (
	"errors"
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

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

	left := m.autoLock - m.idleTime()
	if left >= time.Minute {
		return fmt.Sprintf("🔓 locks in %dm", left/time.Minute)
	}

	return fmt.Sprintf("🔓 locks in %ds", max(1, 1+(left-1)/time.Second))
}

func (m *tuiModel) lock() {
	if m.unlocked != nil {
		m.unlocked.Lock()
	}

	clear(m.accounts)

	password := textinput.New()
	password.Prompt = "Password  "
	password.EchoMode = textinput.EchoPassword
	password.EchoCharacter = '•'
	password.Cursor.SetMode(cursor.CursorStatic)
	password.Width = passwordWidth(m.width)
	password.Focus()
	// Only carry non-sensitive settings and the pending clipboard handler.
	*m = tuiModel{
		locked: true, password: password, vaultName: m.vaultName, vaultPath: m.vaultPath,
		width: m.width, height: m.height, icons: m.icons, autoLock: m.autoLock,
		now: m.now, nowFunc: m.nowFunc, readClip: m.readClip,
	}
}

func passwordWidth(width int) int {
	const (
		maxPasswordWidth     = 32
		passwordWidthPadding = 12
	)

	return max(1, min(maxPasswordWidth, width-passwordWidthPadding))
}

func (m *tuiModel) lockedKey(k tea.KeyMsg) tea.Cmd {
	//nolint:exhaustive // Only handle unlock and exit keys; forward all others.
	switch k.Type {
	case tea.KeyCtrlC, tea.KeyEsc:
		return tea.Quit
	case tea.KeyEnter:
		if m.password.Value() == "" {
			return nil
		}

		v, err := vault.OpenExisting(m.vaultPath, m.password.Value())
		m.password.Reset()

		if err != nil {
			m.unlockError = "Unable to open vault"
			if errors.Is(err, vault.ErrUnlockFailed) {
				m.unlockError = "Incorrect password or damaged vault"
			}

			return nil
		}

		next := newTUIAt(v.List(), m.nowFunc)
		next.unlocked = v
		next.vaultName, next.vaultPath = m.vaultName, m.vaultPath
		next.autoLock, next.icons, next.readClip = m.autoLock, m.icons, m.readClip
		next.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
		*m = *next
	default:
		m.unlockError = ""
		// Consume password pastes here so a late paste cannot reach search.
		if k.Type == tea.KeyCtrlV {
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
		"🔒 Vault "+m.vaultName,
	) + "\n\n" + m.password.View() + "\n\n" + dim.Render(
		"⏎ unlock · esc quit",
	)
	if m.unlockError != "" {
		prompt += "\n" + body.Foreground(red).Render(m.unlockError)
	}

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, prompt)
}
