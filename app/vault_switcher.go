package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/nicksnyder/go-i18n/v2/i18n"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
)

const (
	vaultCardWidth     = 48
	vaultCardBorderPad = 4
	vaultCardPadX      = 2
	maxVisibleVaults   = 10
)

type vaultSwitcherState struct {
	target        string
	targetPath    string
	err           string
	names         []string
	password      textinput.Model
	cursor        int
	offset        int
	needsPassword bool
}

func newSwitchPasswordInput(width int) textinput.Model {
	in := textinput.New()
	in.Prompt = localize.T("tui.lock.password_prompt")
	in.EchoMode = textinput.EchoPassword
	in.EchoCharacter = '•'
	styles := in.Styles()
	styles.Cursor.Blink = false
	in.SetStyles(styles)
	in.SetWidth(passwordWidth(width))
	in.Focus()

	return in
}

func (m *tuiModel) openVaultSwitcher() tea.Cmd {
	if !m.hasMultipleVaults {
		return nil
	}

	listFn := m.listVaults
	if listFn == nil {
		listFn = config.VaultNames
	}

	names, err := listFn()
	if err != nil {
		m.notify(localize.T("tui.vaults.list_error"))
		return nil
	}

	if len(names) <= 1 {
		m.hasMultipleVaults = false
		return nil
	}

	cursor := 0

	for i, name := range names {
		if name == m.vaultName {
			cursor = i
			break
		}
	}

	m.switching = true
	m.switcher = &vaultSwitcherState{
		names:  names,
		cursor: cursor,
	}
	m.switcher.scroll(m.height)

	return nil
}

func (s *vaultSwitcherState) maxVisible(termHeight int) int {
	const chromeLines = 8

	return max(1, min(maxVisibleVaults, termHeight-chromeLines))
}

func (s *vaultSwitcherState) scroll(termHeight int) {
	visible := s.maxVisible(termHeight)
	if s.cursor < s.offset {
		s.offset = s.cursor
	}

	if s.cursor >= s.offset+visible {
		s.offset = s.cursor - visible + 1
	}

	maxOffset := max(0, len(s.names)-visible)
	s.offset = max(0, min(s.offset, maxOffset))
}

func (m *tuiModel) switcherKey(msg tea.KeyPressMsg) tea.Cmd {
	sw := m.switcher
	if sw == nil {
		m.switching = false
		return nil
	}

	if sw.needsPassword {
		return m.switcherPasswordKey(msg)
	}

	switch msg.String() {
	case keyEsc, "q", "v":
		m.switching = false
		m.switcher = nil
	case keyUp, "k":
		if sw.cursor > 0 {
			sw.cursor--
			sw.err = ""
			sw.scroll(m.height)
		}
	case keyDown, "j":
		if sw.cursor < len(sw.names)-1 {
			sw.cursor++
			sw.err = ""
			sw.scroll(m.height)
		}
	case "home", "g":
		sw.cursor = 0
		sw.err = ""
		sw.scroll(m.height)
	case "end", "G":
		sw.cursor = max(0, len(sw.names)-1)
		sw.err = ""
		sw.scroll(m.height)
	case keyEnter:
		m.selectVault(sw.names[sw.cursor])
	}

	return nil
}

func (m *tuiModel) switcherPasswordKey(msg tea.KeyPressMsg) tea.Cmd {
	sw := m.switcher

	switch msg.String() {
	case keyEsc:
		sw.needsPassword = false
		sw.password.Reset()
		sw.target = ""
		sw.targetPath = ""
		sw.err = ""

		return nil
	case keyEnter:
		pass := sw.password.Value()
		if pass == "" {
			return nil
		}

		v, err := vault.OpenExisting(sw.targetPath, pass)
		sw.password.Reset()

		if err != nil {
			sw.err = localize.T("tui.lock.open_error")
			if errors.Is(err, vault.ErrUnlockFailed) {
				sw.err = localize.T("tui.lock.auth_error")
			}

			return nil
		}

		m.applySwitchedVault(sw.target, sw.targetPath, v)

		return nil
	default:
		sw.err = ""
		// Consume password pastes here so a late paste cannot reach search.
		if msg.String() == "ctrl+v" {
			sw.password, _ = sw.password.Update(textinput.Paste())
			return nil
		}

		var cmd tea.Cmd

		sw.password, cmd = sw.password.Update(msg)

		return cmd
	}
}

func (m *tuiModel) switcherPaste(msg tea.Msg) tea.Cmd {
	sw := m.switcher
	if sw == nil || !sw.needsPassword {
		return nil
	}

	sw.err = ""

	var cmd tea.Cmd

	sw.password, cmd = sw.password.Update(msg)

	return cmd
}

func (m *tuiModel) selectVault(name string) {
	sw := m.switcher
	if name == m.vaultName {
		m.switching = false
		m.switcher = nil

		return
	}

	targetPath := config.VaultPath(filepath.Dir(m.vaultPath), name)
	if !vault.Exists(targetPath) {
		sw.err = localize.TWithOpts(&i18n.LocalizeConfig{
			MessageID:    "tui.vaults.missing",
			TemplateData: map[string]string{templateVault: name},
		})

		return
	}

	// Respect the target vault's auth order: FOB_PASS, keychain (unless --password), then prompt.
	if envPass := os.Getenv("FOB_PASS"); envPass != "" {
		v, err := vault.OpenExisting(targetPath, envPass)
		if err == nil {
			m.applySwitchedVault(name, targetPath, v)
			return
		}

		if errors.Is(err, vault.ErrNotFobVault) || errors.Is(err, vault.ErrCorruptVault) {
			sw.err = localize.T("tui.lock.open_error")
			return
		}
	}

	if !m.usePassword {
		openKC := m.openVaultKeychain
		if openKC == nil {
			openKC = func(path string) (*vault.Vault, error) {
				return vault.OpenWithKeychain(path, newKeychain())
			}
		}

		v, err := openKC(targetPath)
		if err == nil {
			m.applySwitchedVault(name, targetPath, v)
			return
		}

		if errors.Is(err, vault.ErrNotFobVault) || errors.Is(err, vault.ErrCorruptVault) {
			sw.err = localize.T("tui.lock.open_error")
			return
		}
	}

	sw.startPasswordPrompt(name, targetPath, m.width)
}

func (s *vaultSwitcherState) startPasswordPrompt(name, path string, width int) {
	s.target = name
	s.targetPath = path
	s.needsPassword = true
	s.password = newSwitchPasswordInput(width)
	s.err = ""
}

func copySessionSettings(dst, src *tuiModel) {
	dst.autoLock = src.autoLock
	dst.clipboardClear = src.clipboardClear
	dst.smartCopy = src.smartCopy
	dst.icons = src.icons
	dst.privacy = src.privacy
	dst.readClip = src.readClip
	dst.listVaults = src.listVaults
	dst.openVaultKeychain = src.openVaultKeychain
	dst.usePassword = src.usePassword
	dst.hasMultipleVaults = src.hasMultipleVaults
}

func (m *tuiModel) applySwitchedVault(name, path string, v *vault.Vault) {
	if m.unlocked != nil {
		m.unlocked.Lock()
	}

	clear(m.accounts)

	next := newTUIAt(v.List(), m.nowFunc)
	next.unlocked = v
	next.vaultName = name
	next.vaultPath = path
	copySessionSettings(next, m)
	next.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	next.notify(localize.TWithOpts(&i18n.LocalizeConfig{
		MessageID:    "tui.vaults.switched",
		TemplateData: map[string]string{templateVault: name},
	}))
	*m = *next
}

func (m *tuiModel) vaultSwitcherView() string {
	sw := m.switcher
	if sw == nil {
		return ""
	}

	cardWidth := min(vaultCardWidth, max(1, m.width-vaultCardBorderPad))

	const borderWidth = 2

	innerWidth := max(1, cardWidth-2*vaultCardPadX-borderWidth)

	shortcut := func(k, desc string) string {
		return accent.Background(panel).Render(k) + " " + body.Background(panel).Render(desc)
	}
	sep := dim.Background(panel).Render(" · ")

	var rows []string

	if sw.needsPassword {
		rows = []string{
			primary.Background(panel).Render(
				localize.TWithOpts(&i18n.LocalizeConfig{
					MessageID:    "tui.lock.title",
					TemplateData: map[string]string{templateVault: sw.target},
				}),
			),
			"",
			sw.password.View(),
			"",
			shortcut("⏎", localize.T("tui.vaults.unlock")) + sep +
				shortcut("esc", localize.T("tui.vaults.back")),
		}
	} else {
		rows = []string{
			primary.Background(panel).Render(localize.T("tui.vaults.title")),
			"",
		}

		visible := sw.maxVisible(m.height)
		end := min(len(sw.names), sw.offset+visible)

		for i := sw.offset; i < end; i++ {
			name := sw.names[i]
			marker := "  "
			nameStyle := body.Background(panel)

			if i == sw.cursor {
				marker = accent.Background(selected).Render("▌ ")
				nameStyle = primary.Background(selected)
			}

			suffix := ""
			if name == m.vaultName {
				suffix = dim.Background(panel).Render(" " + localize.T("tui.vaults.current"))
				if i == sw.cursor {
					suffix = dim.Background(selected).Render(" " + localize.T("tui.vaults.current"))
				}
			}

			line := marker + nameStyle.Render(name) + suffix
			if i == sw.cursor {
				line = lipgloss.NewStyle().Background(selected).Width(innerWidth).Render(line)
			} else {
				line = lipgloss.NewStyle().Background(panel).Width(innerWidth).Render(line)
			}

			rows = append(rows, line)
		}

		rows = append(
			rows,
			"",
			shortcut("↑↓/jk", localize.T("tui.help.move"))+sep+
				shortcut("⏎", localize.T("tui.vaults.switch"))+sep+
				shortcut("esc", localize.T("tui.edit.cancel")),
		)
	}

	if sw.err != "" {
		rows = append(rows, "", body.Background(panel).Foreground(red).Render(sw.err))
	}

	card := lipgloss.NewStyle().
		Background(panel).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#a78bfa")).
		Padding(1, vaultCardPadX).
		Width(cardWidth).
		Render(strings.Join(rows, "\n"))

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
}
