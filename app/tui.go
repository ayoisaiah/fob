package app

import (
	"context"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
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
	clearClipMsg   struct{ code string }
	pendingCopyMsg struct {
		label string
		quit  bool
	}
)

type privacyMode int

const (
	privacyOff privacyMode = iota
	privacySelectedOnly
	privacyHideAll
)

type copiedToast struct {
	validAt   time.Time
	expiresAt time.Time
	label     string
}

type tuiModel struct {
	toastUntil        time.Time
	pendingCopyAt     time.Time
	now               time.Time
	lastActivity      time.Time
	pinned            map[string]bool
	readClip          func() string
	nowFunc           func() time.Time
	listVaults        func() ([]string, error)
	openVaultKeychain func(string) (*vault.Vault, error)
	copied            *copiedToast
	edit              *editState
	switcher          *vaultSwitcherState
	unlocked          *vault.Vault
	help              help.Model
	vaultName         string
	toast             string
	unlockError       string
	vaultPath         string
	rows              []row
	accounts          []vault.Item
	password          textinput.Model
	query             textinput.Model
	cursor            int
	autoLock          time.Duration
	clipboardClear    time.Duration
	smartCopy         time.Duration
	height            int
	width             int
	offset            int
	sharedPeriod      int
	privacy           privacyMode
	locked            bool
	searching         bool
	editing           bool
	switching         bool
	usePassword       bool
	showTTL           bool
	icons             bool
	pendingG          bool
	hasMultipleVaults bool
}

func newPanelInput(placeholder string) textinput.Model {
	in := textinput.New()
	in.Prompt = ""
	in.SetWidth(defaultTermWidth - searchInputPadding)
	in.Placeholder = placeholder
	styles := in.Styles()
	styles.Cursor.Blink = false
	styles.Focused.Placeholder = dim.Background(panel)
	styles.Blurred.Placeholder = dim.Background(panel)
	styles.Focused.Text = body.Background(panel)
	styles.Blurred.Text = body.Background(panel)
	in.SetStyles(styles)

	return in
}

func newTUIModel(items []vault.Item) *tuiModel { return newTUIAt(items, time.Now) }

func newTUIAt(items []vault.Item, now func() time.Time) *tuiModel {
	q := newPanelInput(localize.T("tui.search.placeholder"))
	m := &tuiModel{
		vaultName: config.DefaultVault, accounts: items, icons: true, query: q,
		width: defaultTermWidth, height: defaultTermHeight, now: now(), nowFunc: now,
		pinned:   make(map[string]bool),
		readClip: readPlatformClipboard,
		help:     newHelp(),
	}
	m.lastActivity = m.now
	m.autoLock = config.DefaultAutoLock
	m.clipboardClear = config.DefaultClipboardClear
	m.smartCopy = config.DefaultSmartCopy

	for i := range items {
		if items[i].Pinned {
			m.pinned[items[i].Label()] = true
		}
	}

	m.recomputePeriods()
	m.rebuild("")

	return m
}

func (m *tuiModel) recomputePeriods() {
	// Keep the countdown and column widths stable while filtering.
	m.sharedPeriod = defaultTOTPPeriod
	m.showTTL = false

	if len(m.accounts) > 0 {
		m.sharedPeriod = m.accounts[0].Period
	}

	hasStandard := false

	for i := range m.accounts {
		it := &m.accounts[i]
		hasStandard = hasStandard || it.Period == defaultTOTPPeriod
		m.showTTL = m.showTTL || it.Period != m.sharedPeriod
	}

	if m.showTTL {
		m.sharedPeriod = 0
		if hasStandard {
			m.sharedPeriod = defaultTOTPPeriod
		}
	}
}

func tuiAction(_ context.Context, cmd *cli.Command) error {
	cfg := config.Get()
	if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault.Fmt(enrollmentCommand(cfg.VaultName))
	}

	if _, err := config.EnsureConfigFile(cfg.Paths.Config); err != nil {
		return err
	}

	v, err := openVault(cmd, cfg.Paths.Vault)
	if err != nil {
		return err
	}

	m := newTUIModel(v.List())
	m.vaultName = cfg.VaultName
	m.icons = cfg.Icons
	m.unlocked = v
	m.vaultPath = cfg.Paths.Vault
	m.autoLock = cfg.AutoLock
	m.clipboardClear = cfg.ClipboardClear

	m.smartCopy = cfg.SmartCopy

	m.usePassword = cmd.Bool("password")

	if names, err := config.VaultNames(); err == nil && len(names) > 1 {
		m.hasMultipleVaults = true
	}

	if cmd.Bool("privacy") || cfg.PrivacyMode {
		m.privacy = privacySelectedOnly
	}

	if cmd.Bool("search") || cfg.SearchOnStart {
		m.searching = true
		m.query.Focus()
	}

	p := tea.NewProgram(m)
	if _, err := p.Run(); err != nil {
		return err
	}

	return nil
}

func (m *tuiModel) Init() tea.Cmd {
	tick := tea.Every(time.Second, func(t time.Time) tea.Msg { return TickMsg(t) })
	if m.searching {
		return tea.Batch(tick, m.query.Focus())
	}

	return tick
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

func (m *tuiModel) jump(top bool) {
	start, step := 0, 1
	if !top {
		start, step = len(m.rows)-1, -1
	}

	for i := start; i >= 0 && i < len(m.rows); i += step {
		if m.rows[i].item != nil {
			m.cursor = i
			return
		}
	}
}

func (m *tuiModel) notify(text string) {
	const toastDuration = 2500 * time.Millisecond

	m.copied = nil
	m.toast = text
	m.toastUntil = m.now.Add(toastDuration)
}

func (m *tuiModel) refreshToast() {
	if m.copied != nil {
		m.updateCopiedToast()
		return
	}

	if !m.now.Before(m.toastUntil) {
		m.toast = ""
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

	secs := int(max(1, (left+time.Second-1)/time.Second))
	m.toast = localize.TWithOpts(&i18n.LocalizeConfig{
		MessageID: msgID,
		TemplateData: map[string]any{
			templateLabel:   m.copied.label,
			templateSeconds: secs,
		},
	})
}

func generateCode(it *vault.Item, now time.Time, next bool) (string, error) {
	if next {
		now = now.Add(time.Duration(it.Period) * time.Second)
	}

	return otp.GenerateTOTPAt(it.Secret, it.Period, it.Digits, it.Algorithm.HashFunc(), now)
}

func (m *tuiModel) updateWaitingToast(left time.Duration) {
	secs := int(max(1, (left+time.Second-1)/time.Second))
	m.copied = nil
	m.toast = localize.TWithOpts(&i18n.LocalizeConfig{
		MessageID:    "tui.toast.waiting_next",
		TemplateData: map[string]any{templateSeconds: secs},
	})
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

func (m *tuiModel) copyItem(it *vault.Item, next, quit bool) tea.Cmd {
	if !next && m.smartCopy > 0 && m.smartCopy <= time.Duration(it.Period)*time.Second {
		rem := otp.RemainingDuration(it.Period, m.now)
		if rem < m.smartCopy {
			m.pendingCopyAt = m.now.Add(rem)
			m.updateWaitingToast(rem)

			label := it.Label()

			return tea.Tick(rem, func(time.Time) tea.Msg {
				return pendingCopyMsg{label: label, quit: quit}
			})
		}
	}

	return m.finishCopy(it, next, quit)
}

func (m *tuiModel) finishCopy(it *vault.Item, next, quit bool) tea.Cmd {
	m.pendingCopyAt = time.Time{}

	code, err := generateCode(it, m.now, next)
	if err != nil {
		m.notify(localize.T("tui.toast.generate_error"))
		return nil
	}

	if writeClipboard(code) != nil {
		m.notify(localize.T("tui.toast.clipboard_unavailable"))
		return nil
	}

	if quit {
		return tea.Quit
	}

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

	if m.clipboardClear <= 0 {
		return nil
	}

	return tea.Tick(m.clipboardClear, func(time.Time) tea.Msg { return clearClipMsg{code} })
}

func (m *tuiModel) shouldMaskCode(index int) bool {
	switch m.privacy {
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
	switch m.privacy {
	case privacyOff:
		m.privacy = privacySelectedOnly
		m.notify(localize.T("tui.toast.privacy_selected"))
	case privacySelectedOnly:
		m.privacy = privacyHideAll
		m.notify(localize.T("tui.toast.privacy_hidden"))
	case privacyHideAll:
		m.privacy = privacyOff
		m.notify(localize.T("tui.toast.privacy_off"))
	}
}

func (m *tuiModel) togglePin() {
	if len(m.rows) == 0 {
		return
	}

	label := m.rows[m.cursor].item.Label()

	pin := !m.pinned[label]
	if m.unlocked != nil && m.unlocked.SetPinned(label, pin) != nil {
		m.notify(localize.T("tui.toast.pin_error"))
		return
	}

	if pin {
		m.pinned[label] = true
		maxOrder := 0

		for i := range m.accounts {
			if m.accounts[i].Pinned && m.accounts[i].PinOrder > maxOrder {
				maxOrder = m.accounts[i].PinOrder
			}
		}

		for i := range m.accounts {
			if m.accounts[i].Label() == label {
				m.accounts[i].Pinned = true
				if maxOrder > 0 {
					m.accounts[i].PinOrder = maxOrder + 1
				}

				break
			}
		}
	} else {
		delete(m.pinned, label)

		for i := range m.accounts {
			if m.accounts[i].Label() == label {
				m.accounts[i].Pinned = false
				m.accounts[i].PinOrder = 0

				break
			}
		}
	}

	m.rebuild(label)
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

	if m.unlocked != nil && m.unlocked.SetPinOrder(labels) != nil {
		m.notify(localize.T("tui.toast.pin_error"))
		return
	}

	orders := make(map[string]int, len(labels))
	for i, label := range labels {
		orders[label] = i + 1
	}

	for i := range m.accounts {
		if order, ok := orders[m.accounts[i].Label()]; ok {
			m.accounts[i].PinOrder = order
		}
	}

	m.rebuild(labels[target])
}

//nolint:ireturn // Implements tea.Model.
func (m *tuiModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.now = m.nowFunc()
	// Check before handling a key, even if the next tick has not arrived.
	if !m.locked && m.autoLock > 0 && m.idleTime() >= m.autoLock {
		m.lock()

		if k, ok := msg.(tea.KeyPressMsg); ok && k.String() != keyCtrlC {
			return m, nil
		}
	}

	m.refreshToast()
	defer m.scroll()

	switch msg := msg.(type) {
	case TickMsg:
		if !m.pendingCopyAt.IsZero() && !m.locked {
			if left := m.pendingCopyAt.Sub(m.now); left > 0 {
				m.updateWaitingToast(left)
			} else {
				m.pendingCopyAt = time.Time{}
			}
		}

		cmd := m.Init()

		return m, cmd
	case clearClipMsg:
		if msg.code != "" && m.readClip() == msg.code && writeClipboard("") != nil {
			m.notify(localize.T("tui.toast.clipboard_clear_error"))
		}
	case pendingCopyMsg:
		m.pendingCopyAt = time.Time{}

		if m.locked {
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
		if m.locked {
			m.password.SetWidth(passwordWidth(m.width))
			m.password.SetCursor(m.password.Position())

			return m, nil
		}

		if m.switching && m.switcher != nil {
			m.switcher.scroll(m.height)

			if m.switcher.needsPassword {
				m.switcher.password.SetWidth(passwordWidth(m.width))
				m.switcher.password.SetCursor(m.switcher.password.Position())
			}

			return m, nil
		}

		m.query.SetWidth(max(1, m.width-searchInputPadding))
		m.query.SetCursor(m.query.Position())
	case tea.KeyPressMsg:
		cmd := m.handleKeyMsg(msg)
		return m, cmd
	default:
		if _, ok := msg.(tea.PasteMsg); ok && m.locked {
			m.unlockError = ""

			var cmd tea.Cmd

			m.password, cmd = m.password.Update(msg)

			return m, cmd
		}

		if m.switching {
			cmd := m.switcherPaste(msg)
			return m, cmd
		}

		if m.editing {
			cmd := m.editPaste(msg)
			return m, cmd
		}

		if m.searching {
			cmd := m.input(msg)
			return m, cmd
		}
	}

	return m, nil
}

func (m *tuiModel) handleKeyMsg(msg tea.KeyPressMsg) tea.Cmd {
	if m.locked {
		return m.lockedKey(msg)
	}

	if msg.String() == keyCtrlC {
		return tea.Quit
	}

	if m.switching {
		m.lastActivity = m.now
		return m.switcherKey(msg)
	}

	if m.editing {
		m.lastActivity = m.now
		return m.editKey(msg)
	}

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
			if m.query.Value() != "" {
				m.query.Reset()
				m.rebuild("")
			} else {
				m.searching = false
				m.query.Blur()
			}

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
		m.searching = true
		return m.query.Focus()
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
	case key.Matches(msg, keys.edit):
		return m.startEdit()
	case key.Matches(msg, keys.add):
		m.notify(localize.T("tui.toast.coming_soon"))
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
	before := m.query.Value()

	var cmd tea.Cmd

	m.query, cmd = m.query.Update(msg)
	if m.query.Value() != before {
		m.rebuild("")
	}

	return cmd
}
