package app

import (
	"context"
	"errors"
	"os"
	"slices"
	"time"

	"github.com/ayoisaiah/fob/internal/account"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/urfave/cli/v3"
	"golang.design/x/clipboard"

	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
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
	clearClipMsg   struct{ code string }
	pendingCopyMsg struct {
		label string
		gen   uint64 // incremented on new copy, lock, unlock, vault switch, edit, and delete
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

type cachedCode struct {
	code    string
	counter uint64
}

type tuiModel struct {
	pendingClearCode  string
	pendingClearAt    time.Time
	toastUntil        time.Time
	pendingCopyAt     time.Time
	now               time.Time
	lastActivity      time.Time
	decodedKeys       map[string][]byte
	codeCache         map[string]cachedCode
	readClip          func() string
	readEnrollClip    func() (*account.Entry, error)
	nowFunc           func() time.Time
	listVaults        func() ([]string, error)
	openVaultKeychain func(string) (*vault.Vault, error)
	copied            *copiedToast
	edit              *editState
	confirmDelete     *deleteState
	switcher          *vaultSwitcherState
	qr                *qrState
	unlocked          *vault.Vault
	help              help.Model
	vaultName         string
	toast             string
	pendingCopyLabel  string
	unlockError       string
	vaultPath         string
	rows              []row
	accounts          []account.Entry
	password          textinput.Model
	query             textinput.Model
	theme             theme
	settings          tuiSettings
	copyGen           uint64
	screen            screen
	cursor            int
	height            int
	width             int
	offset            int
	sharedPeriod      int
	searching         bool
	mixedPeriods      bool
	pendingG          bool
	toastNeutral      bool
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
	return m.settings.themeMode == "" || m.settings.themeMode == config.ThemeAuto
}

func newTUIModel(items []account.Entry) *tuiModel { return newTUIAt(items, time.Now) }

func newTUIAt(items []account.Entry, now func() time.Time) *tuiModel {
	t := newTheme(true)
	q := newPanelInput(localize.T("tui.search.placeholder"), &t)
	m := &tuiModel{
		vaultName: config.DefaultVault, accounts: items, query: q,
		width: defaultTermWidth, height: defaultTermHeight, now: now(), nowFunc: now,
		readClip: readPlatformClipboard,
		readEnrollClip: func() (*account.Entry, error) {
			return otpauth.ReadClipboard(context.Background(), clipboard.Init)
		},
		help:  newHelp(&t),
		theme: t,
		settings: tuiSettings{
			themeMode:      config.ThemeAuto,
			icons:          true,
			autoLock:       config.DefaultAutoLock,
			clipboardClear: config.DefaultClipboardClear,
			smartCopy:      config.DefaultMinValidity,
		},
	}
	m.lastActivity = m.now

	m.recomputePeriods()
	m.rebuild("")

	return m
}

func (m *tuiModel) recomputePeriods() {
	// Keep the countdown stable while filtering.
	m.sharedPeriod = defaultTOTPPeriod
	m.mixedPeriods = false

	if len(m.accounts) > 0 {
		m.sharedPeriod = m.accounts[0].Period
	}

	hasStandard := false

	for i := range m.accounts {
		it := &m.accounts[i]
		hasStandard = hasStandard || it.Period == defaultTOTPPeriod
		m.mixedPeriods = m.mixedPeriods || it.Period != m.sharedPeriod
	}

	if m.mixedPeriods {
		m.sharedPeriod = 0
		if hasStandard {
			m.sharedPeriod = defaultTOTPPeriod
		}
	}
}

func tuiAction(cmd *cli.Command, cfg *config.Config) error {
	if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault(cfg.VaultName)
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

	switch cfg.Theme {
	case config.ThemeLight:
		m.applyTheme(false)
	case config.ThemeDark:
		m.applyTheme(true)
	default:
		// Detect before starting Bubble Tea so the first frame doesn't flash dark on light terminals.
		if isTerminal(os.Stdin) && isTerminal(os.Stdout) {
			m.applyTheme(lipgloss.HasDarkBackground(os.Stdin, os.Stdout))
		}
	}

	if names, err := config.VaultNames(); err == nil && len(names) > 1 {
		m.settings.multipleVaults = true
	}

	if cmd.Bool("privacy") || cfg.PrivacyMode {
		m.settings.privacy = privacySelectedOnly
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

	secs := int(max(1, (left+time.Second-1)/time.Second))
	m.toastNeutral = false
	m.toast = localize.Tf(msgID, map[string]any{
		templateLabel:   m.copied.label,
		templateSeconds: secs,
	})
}

func (m *tuiModel) cachedCode(it *account.Entry, now time.Time, next bool) (string, error) {
	var counter uint64

	if it.EffectiveType() == account.TypeHOTP {
		counter = it.Counter
		if next {
			counter++
		}
	} else {
		if it.Period <= 0 {
			return "", otp.ErrInvalidPeriod
		}

		if next {
			now = now.Add(time.Duration(it.Period) * time.Second)
		}

		unixTime := now.Unix()
		if unixTime < 0 {
			return "", otp.ErrInvalidTime
		}

		counter = uint64(unixTime) / uint64(it.Period)
	}

	label := it.Label()

	cacheKey := label
	if next {
		cacheKey = label + "\x00next"
	}

	if m.codeCache == nil {
		m.codeCache = make(map[string]cachedCode)
	}

	if c, ok := m.codeCache[cacheKey]; ok && c.counter == counter {
		return c.code, nil
	}

	entry := *it
	if entry.EffectiveType() == account.TypeHOTP {
		entry.Counter = counter
	}

	if m.decodedKeys == nil {
		m.decodedKeys = make(map[string][]byte)
	}

	secretKey, ok := m.decodedKeys[label]
	if !ok {
		var err error

		secretKey, err = otp.DecodeSecret(entry.Secret)
		if err != nil {
			return "", err
		}

		m.decodedKeys[label] = secretKey
	}

	code, err := entry.GenerateWithKeyAt(secretKey, now)
	if err != nil {
		return "", err
	}

	m.codeCache[cacheKey] = cachedCode{counter: counter, code: code}

	return code, nil
}

func (m *tuiModel) clearCodeCache() {
	for k, v := range m.decodedKeys {
		clear(v)
		delete(m.decodedKeys, k)
	}

	clear(m.codeCache)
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
	secs := int(max(1, (left+time.Second-1)/time.Second))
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

func (m *tuiModel) flushPendingClipboardClear() {
	if m.pendingClearCode == "" {
		return
	}

	remaining := m.pendingClearAt.Sub(m.now)
	if remaining <= 0 {
		remaining = time.Millisecond
	}

	_ = scheduleClipboardClear(m.pendingClearCode, remaining)
	m.pendingClearCode = ""
	m.pendingClearAt = time.Time{}
}

func (m *tuiModel) handleClearClip(code string) {
	if code == m.pendingClearCode {
		m.pendingClearCode = ""
		m.pendingClearAt = time.Time{}
	}

	if code != "" && m.readClip() == code && writeClipboard("") != nil {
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
	if !next && it.IsTimeBased() && m.settings.smartCopy > 0 &&
		m.settings.smartCopy <= time.Duration(it.Period)*time.Second {
		rem := otp.RemainingDuration(it.Period, m.now)
		if rem < m.settings.smartCopy {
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

	if quit {
		if m.settings.clipboardClear > 0 {
			_ = scheduleClipboardClear(code, m.settings.clipboardClear)
		}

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

	m.pendingClearCode = code
	m.pendingClearAt = m.now.Add(m.settings.clipboardClear)

	return tea.Tick(
		m.settings.clipboardClear,
		func(time.Time) tea.Msg { return clearClipMsg{code} },
	)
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
		m.handleClearClip(msg.code)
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
		if m.screen == screenLocked {
			m.password.SetWidth(passwordWidth(m.width))
			m.password.SetCursor(m.password.Position())

			return m, nil
		}

		if m.screen == screenSwitcher && m.switcher != nil {
			m.switcher.scroll(m.height)

			if m.switcher.needsPassword {
				m.switcher.password.SetWidth(passwordWidth(m.width))
				m.switcher.password.SetCursor(m.switcher.password.Position())
			}

			return m, nil
		}

		if m.screen == screenEdit && m.edit != nil {
			m.edit.resize(m.width)
			return m, nil
		}

		queryPad := searchInputPadding
		if m.width < compactColumnsMinWidth {
			queryPad = 6
		}

		m.query.SetWidth(max(1, m.width-queryPad))
		m.query.SetCursor(m.query.Position())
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
		m.flushPendingClipboardClear()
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
		m.flushPendingClipboardClear()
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
	before := m.query.Value()

	var cmd tea.Cmd

	m.query, cmd = m.query.Update(msg)
	if m.query.Value() != before {
		m.rebuild("")
	}

	return cmd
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
