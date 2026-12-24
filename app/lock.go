package app

import (
	"errors"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
)

func (m *tuiModel) idleTime() time.Duration {
	// Some platforms pause the monotonic clock during system sleep.
	return max(m.now.Sub(m.lastActivity), m.now.Round(0).Sub(m.lastActivity.Round(0)))
}

func (m *tuiModel) lockStatus() string {
	if m.settings.autoLock <= 0 {
		return ""
	}

	// Align to whole seconds so sub-second tick jitter does not skip or repeat counts.
	idle := max(0, m.now.Round(time.Second).Sub(m.lastActivity.Round(time.Second)))

	left := max(0, m.settings.autoLock-idle)
	if left >= time.Minute {
		return localize.Tf("tui.lock.status_min", map[string]any{
			"Minutes": int((left + time.Minute - 1) / time.Minute),
		})
	}

	return localize.Tf("tui.lock.status_sec", map[string]any{
		templateSeconds: ceilSeconds(left),
	})
}

func (m *tuiModel) endVaultSession() {
	m.copyGen++
	if m.unlocked != nil {
		m.unlocked.Lock()
	}

	clear(m.accounts)
}

func (m *tuiModel) lock() {
	m.endVaultSession()
	*m = tuiModel{
		tuiSession: m.tuiSession,
		screen:     screenLocked,
		password:   newPasswordInput(m.width),
		vaultName:  m.vaultName,
		vaultPath:  m.vaultPath,
		width:      m.width,
		height:     m.height,
		now:        m.now,
		theme:      m.theme,
	}
}

func passwordWidth(width int) int {
	const (
		maxPasswordWidth     = 32
		passwordWidthPadding = 12
	)

	return max(1, min(maxPasswordWidth, width-passwordWidthPadding))
}

func unlockPasswordKey(
	password *textinput.Model,
	unlockErr *string,
	vaultPath string,
	k tea.KeyPressMsg,
	onUnlock func(*vault.Vault),
) tea.Cmd {
	switch k.String() {
	case keyEnter:
		pass := password.Value()
		if pass == "" {
			return nil
		}

		v, err := vault.OpenExisting(vaultPath, pass)

		password.Reset()

		if err != nil {
			*unlockErr = localize.T("tui.lock.open_error")
			if errors.Is(err, vault.ErrUnlockFailed) {
				*unlockErr = localize.T("tui.lock.auth_error")
			}

			return nil
		}

		onUnlock(v)

		return nil
	default:
		*unlockErr = ""
		// Consume password pastes here so a late paste cannot reach search.
		if k.String() == "ctrl+v" {
			*password, _ = password.Update(textinput.Paste())
			return nil
		}

		var cmd tea.Cmd

		*password, cmd = password.Update(k)

		return cmd
	}
}

func (m *tuiModel) lockedKey(k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case keyCtrlC, keyEsc:
		return tea.Quit
	default:
		return unlockPasswordKey(&m.password, &m.unlockError, m.vaultPath, k, func(v *vault.Vault) {
			m.load(m.vaultName, m.vaultPath, v)
		})
	}
}

func (m *tuiModel) lockView() string {
	prompt := m.theme.text.Render(
		localize.Tf("tui.lock.title", map[string]any{templateVault: m.vaultName}),
	) + "\n\n" + m.password.View() + "\n\n" + m.theme.dim.Render(
		localize.T("tui.lock.hint"),
	)
	if m.unlockError != "" {
		prompt += "\n" + m.theme.body.Foreground(m.theme.urgent).Render(m.unlockError)
	}

	return lipgloss.NewStyle().
		MaxWidth(m.width).
		MaxHeight(m.height).
		Render(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, prompt))
}
