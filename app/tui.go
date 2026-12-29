package app

import (
	"context"
	"os"
	"time"

	"github.com/ayoisaiah/fob/internal/account"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/urfave/cli/v3"
	"golang.design/x/clipboard"

	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otpauth"
	"github.com/ayoisaiah/fob/internal/vault"
)

const (
	keyCtrlC           = "ctrl+c"
	keyEsc             = "esc"
	keyEnter           = "enter"
	keyUp              = "up"
	keyDown            = "down"
	defaultTermWidth   = 80
	defaultTermHeight  = 24
	searchInputPadding = 24
	templateSeconds    = "Seconds"
	templateVault      = "Vault"
	templateLabel      = "Label"
)

type (
	TickMsg        time.Time
	clearClipMsg   time.Time
	pendingCopyMsg struct {
		label string
		gen   uint64 // incremented on new copy, lock, vault switch, edit, and delete
		quit  bool
	}
)

type screen int

const (
	screenList screen = iota
	screenLocked
	screenEdit
	screenDelete
	screenSwitcher
	screenQR
)

type privacyMode int

const (
	privacyOff privacyMode = iota
	privacySelectedOnly
	privacyHideAll
)

type tuiSettings struct {
	themeMode      string
	defaults       account.Entry
	autoLock       time.Duration
	clipboardClear time.Duration
	smartCopy      time.Duration
	privacy        privacyMode
	icons          bool
	usePassword    bool
	multipleVaults bool
}

type copiedToast struct {
	validAt   time.Time
	expiresAt time.Time
	label     string
}

// Cleanup belongs to the program even when the active vault changes.
type tuiSession struct {
	pendingClearCode  string
	pendingClearAt    time.Time
	readClip          func() string
	readEnrollClip    func() (*account.Entry, error)
	nowFunc           func() time.Time
	listVaults        func() ([]string, error)
	openVaultKeychain func(string) (*vault.Vault, error)
	settings          tuiSettings
	copyGen           uint64
}

type clipboardState struct {
	pendingCopyAt    time.Time
	copied           *copiedToast
	pendingCopyLabel string
}

type tuiModel struct {
	toastUntil    time.Time
	now           time.Time
	lastActivity  time.Time
	edit          *editState
	confirmDelete *deleteState
	switcher      *vaultSwitcherState
	qr            *qrState
	unlocked      *vault.Vault
	help          help.Model
	theme         theme
	clipboardState
	vaultPath   string
	toast       string
	unlockError string
	vaultName   string
	rows        []row
	accounts    []account.Entry
	password    textinput.Model
	searchList
	tuiSession
	screen       screen
	height       int
	width        int
	sharedPeriod int
	mixedPeriods bool
	pendingG     bool
	toastNeutral bool
}

func newPanelInput(placeholder string, t *theme) textinput.Model {
	in := textinput.New()
	in.Prompt = ""
	in.SetWidth(defaultTermWidth - searchInputPadding)
	in.Placeholder = placeholder
	applyPanelInputTheme(&in, t)

	return in
}

func applyPanelInputTheme(in *textinput.Model, t *theme) {
	styles := in.Styles()
	styles.Cursor.Blink = false
	styles.Focused.Placeholder = t.dim.Background(t.panel)
	styles.Blurred.Placeholder = t.dim.Background(t.panel)
	styles.Focused.Text = t.body.Background(t.panel)
	styles.Blurred.Text = t.body.Background(t.panel)
	in.SetStyles(styles)
}

func (m *tuiModel) applyTheme(isDark bool) {
	m.theme = newTheme(isDark)
	applyPanelInputTheme(&m.query, &m.theme)
	applyHelpTheme(&m.help, &m.theme)

	if m.edit != nil {
		for _, in := range []*textinput.Model{
			&m.edit.issuer,
			&m.edit.account,
			&m.edit.secret,
			&m.edit.period,
			&m.edit.pin,
		} {
			applyPanelInputTheme(in, &m.theme)
		}
	}
}

func (m *tuiModel) themeIsAuto() bool {
	return themeIsAuto(m.settings.themeMode)
}

func newTUIModel(items []account.Entry) *tuiModel { return newTUIAt(items, time.Now) }

func newTUIAt(items []account.Entry, now func() time.Time) *tuiModel {
	t := newTheme(true)
	q := newPanelInput(localize.T("tui.search.placeholder"), &t)
	m := &tuiModel{
		vaultName: config.DefaultVault, accounts: items, searchList: searchList{query: q},
		width: defaultTermWidth, height: defaultTermHeight, now: now(),
		help: newHelp(&t), theme: t,
		tuiSession: tuiSession{
			nowFunc: now, readClip: readPlatformClipboard,
			readEnrollClip: func() (*account.Entry, error) {
				return otpauth.ReadClipboard(context.Background(), clipboard.Init)
			},
			settings: tuiSettings{
				themeMode:      config.ThemeAuto,
				icons:          true,
				autoLock:       config.DefaultAutoLock,
				clipboardClear: config.DefaultClipboardClear,
				smartCopy:      config.DefaultMinValidity,
			},
		},
	}
	m.lastActivity = m.now

	m.recomputePeriods()
	m.rebuild("")

	return m
}

func (m *tuiModel) recomputePeriods() {
	// Keep the countdown stable while filtering.
	m.sharedPeriod = account.DefaultPeriod
	m.mixedPeriods = false

	if len(m.accounts) == 0 {
		return
	}

	first := true
	hasStandard := false

	for i := range m.accounts {
		it := &m.accounts[i]
		if !it.IsTimeBased() {
			continue
		}

		if first {
			m.sharedPeriod = it.Period
			first = false
		}

		hasStandard = hasStandard || it.Period == account.DefaultPeriod
		m.mixedPeriods = m.mixedPeriods || it.Period != m.sharedPeriod
	}

	if first {
		m.sharedPeriod = 0
		return
	}

	if m.mixedPeriods {
		m.sharedPeriod = 0
		if hasStandard {
			m.sharedPeriod = account.DefaultPeriod
		}
	}
}

func tuiAction(cmd *cli.Command, cfg *config.Config) error {
	if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault(cfg.VaultName)
	}

	v, err := openVault(cmd, cfg.Paths.Vault, cmd.Bool("password"))
	if err != nil {
		return err
	}

	m := newTUIModel(v.List())
	m.vaultName = cfg.VaultName
	m.unlocked = v
	m.vaultPath = cfg.Paths.Vault
	m.settings = tuiSettings{
		themeMode:      cfg.Theme,
		defaults:       cfg.Defaults,
		icons:          cfg.Icons,
		autoLock:       cfg.AutoLock,
		clipboardClear: cfg.ClipboardClear,
		smartCopy:      cfg.MinValidity,
		usePassword:    cmd.Bool("password"),
	}

	// Detect before starting Bubble Tea so the first frame doesn't flash dark on light terminals.
	m.applyTheme(resolveIsDark(cfg.Theme, os.Stdin, os.Stdout))

	if names, err := config.VaultNames(); err == nil && len(names) > 1 {
		m.settings.multipleVaults = true
	}

	if cmd.Bool("privacy") || cfg.PrivacyMode {
		m.settings.privacy = privacySelectedOnly
	}

	if cmd.Bool("search") || cfg.SearchOnStart {
		m.focusSearch()
	}

	p := tea.NewProgram(m)
	defer m.flushPendingClipboardClear(cmd.ErrWriter)

	if _, err := p.Run(); err != nil {
		return err
	}

	return nil
}

func tickCmd() tea.Cmd {
	return tea.Every(time.Second, func(t time.Time) tea.Msg { return TickMsg(t) })
}

func (m *tuiModel) Init() tea.Cmd {
	cmds := []tea.Cmd{tickCmd()}
	if m.themeIsAuto() {
		cmds = append(cmds, tea.RequestBackgroundColor)
	}

	if m.searching {
		cmds = append(cmds, m.query.Focus())
	}

	return tea.Batch(cmds...)
}

//nolint:ireturn // Implements tea.Model.
func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.now = m.nowFunc()
	// Check before handling a key, even if the next tick has not arrived.
	if m.screen != screenLocked && m.settings.autoLock > 0 && m.idleTime() >= m.settings.autoLock {
		m.lock()

		if k, ok := msg.(tea.KeyPressMsg); ok && k.String() != keyCtrlC {
			return m, nil
		}
	}

	m.refreshToast()
	defer m.scroll()

	switch msg := msg.(type) {
	case TickMsg:
		if !m.pendingCopyAt.IsZero() && m.screen != screenLocked {
			if left := m.pendingCopyAt.Sub(m.now); left > 0 {
				m.updateWaitingToast(left)
			} else {
				m.clearPendingCopy()
			}
		}

		return m, tickCmd()
	case tea.BackgroundColorMsg:
		if m.themeIsAuto() {
			m.applyTheme(msg.IsDark())
		}
	case clearClipMsg:
		m.handleClearClip(time.Time(msg))
	case pendingCopyMsg:
		if msg.gen != m.copyGen {
			return m, nil
		}

		m.clearPendingCopy()

		if m.screen == screenLocked {
			return m, nil
		}

		for i := range m.accounts {
			if m.accounts[i].Label() == msg.label {
				cmd := m.finishCopy(&m.accounts[i], false, msg.quit)
				return m, cmd
			}
		}
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height

		switch m.screen {
		case screenLocked:
			m.password.SetWidth(passwordWidth(m.width))
			m.password.SetCursor(m.password.Position())
		case screenSwitcher:
			if m.switcher != nil {
				m.switcher.scroll(m.height)

				if m.switcher.needsPassword {
					m.switcher.password.SetWidth(passwordWidth(m.width))
					m.switcher.password.SetCursor(m.switcher.password.Position())
				}
			}
		case screenEdit:
			if m.edit != nil {
				m.edit.resize(m.width)
			}
		case screenList, screenDelete, screenQR:
		}

		queryPad := searchInputPadding
		if m.width < compactColumnsMinWidth {
			queryPad = 6
		}

		m.resize(m.width, queryPad)
	case tea.KeyPressMsg:
		cmd := m.handleKeyMsg(msg)
		return m, cmd
	default:
		cmd := m.handleScreenMsg(msg)
		return m, cmd
	}

	return m, nil
}

func (m *tuiModel) handleScreenMsg(msg tea.Msg) tea.Cmd {
	switch m.screen {
	case screenLocked:
		if _, ok := msg.(tea.PasteMsg); ok {
			m.unlockError = ""

			var cmd tea.Cmd

			m.password, cmd = m.password.Update(msg)

			return cmd
		}
	case screenSwitcher:
		return m.switcherPaste(msg)
	case screenEdit:
		return m.editPaste(msg)
	case screenDelete, screenQR:
		return nil
	case screenList:
		if m.searching {
			return m.input(msg)
		}
	}

	return nil
}

func (m *tuiModel) handleKeyMsg(msg tea.KeyPressMsg) tea.Cmd {
	if m.screen == screenLocked {
		return m.lockedKey(msg)
	}

	if msg.String() == keyCtrlC {
		return tea.Quit
	}

	switch m.screen {
	case screenSwitcher:
		m.lastActivity = m.now
		return m.switcherKey(msg)
	case screenEdit:
		m.lastActivity = m.now
		return m.editKey(msg)
	case screenDelete:
		m.lastActivity = m.now
		return m.deleteKey(msg)
	case screenQR:
		m.lastActivity = m.now
		return m.qrKey(msg)
	case screenList, screenLocked:
	}

	return m.listKey(msg)
}
