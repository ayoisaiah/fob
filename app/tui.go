package app

import (
	"context"
	"fmt"
	"time"

	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/urfave/cli/v3"
	"golang.design/x/clipboard"
)

type TickMsg time.Time
type clearClipMsg struct{ code string }

type tuiModel struct {
	vaultName                     string
	accounts                      []vault.Item
	icons                         bool
	rows                          []row
	sharedPeriod                  int
	showTTL                       bool
	cursor, offset, width, height int
	query                         textinput.Model
	searching                     bool
	help                          help.Model
	pinned                        map[string]bool
	vaultPath                     string
	unlocked                      *vault.Vault
	autoLock                      time.Duration
	lastActivity                  time.Time
	locked                        bool
	password                      textinput.Model
	unlockError                   string
	readClip                      func() string
	toast                         string
	toastUntil, now               time.Time
	nowFunc                       func() time.Time
}

func newTUIModel(items []vault.Item) *tuiModel { return newTUIAt(items, time.Now) }

func newTUIAt(items []vault.Item, now func() time.Time) *tuiModel {
	q := textinput.New()
	q.Prompt = ""
	q.Width = 80 - 24
	q.Placeholder = "search issuer or account"
	q.Cursor.SetMode(cursor.CursorStatic)
	q.PlaceholderStyle = dim.Background(panel)
	q.TextStyle = body.Background(panel)
	m := &tuiModel{vaultName: config.DefaultVault, accounts: items, icons: true, query: q, width: 80, height: 24, now: now(), nowFunc: now,
		pinned:   make(map[string]bool),
		readClip: func() string { return string(clipboard.Read(clipboard.FmtText)) }, help: newHelp()}
	m.lastActivity = m.now
	m.autoLock = config.DefaultAutoLock
	// Keep the countdown and column widths stable while filtering.
	m.sharedPeriod = 30
	if len(items) > 0 {
		m.sharedPeriod = items[0].Period
	}
	hasStandard := false
	for _, it := range items {
		hasStandard = hasStandard || it.Period == 30
		m.showTTL = m.showTTL || it.Period != m.sharedPeriod
		if it.Pinned {
			m.pinned[it.Label()] = true
		}
	}
	if m.showTTL {
		m.sharedPeriod = 0
		if hasStandard {
			m.sharedPeriod = 30
		}
	}
	m.rebuild("")
	return m
}

func tuiAction(_ context.Context, _ *cli.Command) error {
	cfg := config.Get()
	if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault.Fmt(enrollmentCommand(cfg.VaultName))
	}

	pass, err := vault.GetMasterPassword(false)
	if err != nil {
		return err
	}

	v, err := vault.OpenExisting(cfg.Paths.Vault, pass)
	if err != nil {
		return err
	}

	m := newTUIModel(v.List())
	m.vaultName = cfg.VaultName
	m.icons = cfg.Icons
	m.unlocked = v
	m.vaultPath = cfg.Paths.Vault
	m.autoLock = cfg.AutoLock

	p := tea.NewProgram(m, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		return err
	}

	return nil
}

func (m *tuiModel) Init() tea.Cmd {
	return tea.Every(time.Second, func(t time.Time) tea.Msg { return TickMsg(t) })
}

func (m *tuiModel) rebuild(keep string) {
	m.rows = buildRows(m.accounts, m.query.Value(), m.pinned)
	m.cursor = 0
	for i, r := range m.rows {
		if r.item != nil && (keep == "" || r.item.Label() == keep) {
			m.cursor = i
			break
		}
	}
}

func (m *tuiModel) move(step int) {
	for i := m.cursor + step; i >= 0 && i < len(m.rows); i += step {
		if m.rows[i].item != nil {
			m.cursor = i
			return
		}
	}
}

func (m *tuiModel) notify(text string) {
	m.toast = text
	m.toastUntil = m.now.Add(2500 * time.Millisecond)
}

func generateCode(it *vault.Item, now time.Time, next bool) (string, error) {
	if next {
		now = now.Add(time.Duration(it.Period) * time.Second)
	}
	return otp.GenerateTOTPAt(it.Secret, it.Period, it.Digits, it.Algorithm.HashFunc(), now)
}

func (m *tuiModel) copySelected(next bool) tea.Cmd {
	if len(m.rows) == 0 {
		return nil
	}
	it := m.rows[m.cursor].item
	code, err := generateCode(it, m.now, next)
	if err != nil {
		m.notify("Unable to generate code")
		return nil
	}
	if writeClipboard(code) != nil {
		m.notify("clipboard unavailable")
		return nil
	}
	m.notify(fmt.Sprintf("✓ Copied %s · clipboard clears in 20s", it.Issuer))
	return tea.Tick(20*time.Second, func(time.Time) tea.Msg { return clearClipMsg{code} })
}

func (m *tuiModel) togglePin() {
	if len(m.rows) == 0 {
		return
	}
	label := m.rows[m.cursor].item.Label()
	pin := !m.pinned[label]
	if m.unlocked != nil && m.unlocked.SetPinned(label, pin) != nil {
		m.notify("Could not save pin")
		return
	}
	if pin {
		m.pinned[label] = true
	} else {
		delete(m.pinned, label)
	}
	m.rebuild(label)
}

func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.now = m.nowFunc()
	// Check before handling a key, even if the next tick has not arrived.
	if !m.locked && m.autoLock > 0 && m.idleTime() >= m.autoLock {
		m.lock()
		if k, ok := msg.(tea.KeyMsg); ok && k.Type != tea.KeyCtrlC {
			return m, nil
		}
	}
	if !m.now.Before(m.toastUntil) {
		m.toast = ""
	}
	defer m.scroll()
	switch msg := msg.(type) {
	case TickMsg:
		return m, m.Init()
	case clearClipMsg:
		if msg.code != "" && m.readClip() == msg.code && writeClipboard("") != nil {
			m.notify("Could not clear clipboard")
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if m.locked {
			m.password.Width = passwordWidth(m.width)
			m.password.SetCursor(m.password.Position())
			return m, nil
		}
		m.query.Width = max(1, m.width-24)
		m.query.SetCursor(m.query.Position())
	case tea.KeyMsg:
		if m.locked {
			return m, m.lockedKey(msg)
		}
		m.lastActivity = m.now
		switch {
		case msg.Type == tea.KeyCtrlC:
			return m, tea.Quit
		case msg.Type == tea.KeyUp:
			m.move(-1)
		case msg.Type == tea.KeyDown:
			m.move(1)
		case msg.Type == tea.KeyEnter:
			return m, m.copySelected(false)
		case m.searching:
			if msg.Type == tea.KeyEsc {
				if m.query.Value() != "" {
					m.query.Reset()
					m.rebuild("")
				} else {
					m.searching = false
					m.query.Blur()
				}
				return m, nil
			}
			return m, m.input(msg)
		case key.Matches(msg, keys.lock):
			m.lock()
		case key.Matches(msg, keys.quit):
			return m, tea.Quit
		case key.Matches(msg, keys.search):
			m.searching = true
			return m, m.query.Focus()
		case key.Matches(msg, keys.move):
			if msg.String() == "k" {
				m.move(-1)
			} else {
				m.move(1)
			}
		case key.Matches(msg, keys.copy):
			return m, m.copySelected(false)
		case key.Matches(msg, keys.next):
			return m, m.copySelected(true)
		case key.Matches(msg, keys.pin):
			m.togglePin()
		case key.Matches(msg, keys.help):
			m.help.ShowAll = !m.help.ShowAll
		case key.Matches(msg, keys.add, keys.edit):
			m.notify("coming soon")
		}
	default:
		if m.searching {
			return m, m.input(msg)
		}
	}
	return m, nil
}

func (m *tuiModel) input(msg tea.Msg) tea.Cmd {
	before := m.query.Value()
	var cmd tea.Cmd
	m.query, cmd = m.query.Update(msg)
	if m.query.Value() != before {
		m.rebuild("")
	}
	return cmd
}
