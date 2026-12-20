package app

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/otpauth"
	"github.com/ayoisaiah/fob/internal/vault"
)

const (
	editFieldIssuer = iota
	editFieldAccount
	editFieldSecret
	editFieldAlgorithm
	editFieldDigits
	editFieldPeriod
	editFieldCount
)

const (
	editCardWidth       = 56
	editInputWidth      = 34
	editLabelWidth      = 12
	editPeriodMaxLen    = 6
	defaultTOTPPeriod   = 30
	defaultTOTPDigits   = 6
	editCardBorderPad   = 4
	editCardPadX        = 2
	editSelectorLeftKey = "left"
)

var (
	editAlgorithms = []account.Algorithm{account.AlgoSHA1, account.AlgoSHA256, account.AlgoSHA512}
	editDigits     = []int{6, 7, 8}
)

type editState struct {
	target           string
	origSecret       string
	origAlgo         account.Algorithm
	err              string
	issuer           textinput.Model
	account          textinput.Model
	secret           textinput.Model
	period           textinput.Model
	focus            int
	origDigits       int
	origPeriod       int
	algoIdx          int
	digitsIdx        int
	showSecret       bool
	confirmSensitive bool
	creating         bool
	fromClipboard    bool
}

func newEditInput(value string, t *theme) textinput.Model {
	in := newPanelInput("", t)
	in.SetWidth(editInputWidth)
	in.SetValue(value)
	in.CursorEnd()

	return in
}

func newFormState(it *account.Entry, t *theme) *editState {
	algoIdx := max(0, slices.Index(editAlgorithms, it.Algorithm))
	digitsIdx := max(0, slices.Index(editDigits, it.Digits))

	period := it.Period
	if period <= 0 {
		period = defaultTOTPPeriod
	}

	secret := newEditInput(it.Secret, t)
	secret.EchoMode = textinput.EchoPassword
	secret.EchoCharacter = '•'

	ed := &editState{
		target:     it.Label(),
		origSecret: it.Secret,
		origAlgo:   it.Algorithm,
		origDigits: it.Digits,
		origPeriod: period,
		issuer:     newEditInput(it.Issuer, t),
		account:    newEditInput(it.Account, t),
		secret:     secret,
		period:     newEditInput(strconv.Itoa(period), t),
		algoIdx:    algoIdx,
		digitsIdx:  digitsIdx,
	}
	ed.period.CharLimit = editPeriodMaxLen
	ed.issuer.Placeholder = localize.T("tui.edit.issuer_placeholder")
	ed.account.Placeholder = localize.T("tui.edit.account_placeholder")
	ed.secret.Placeholder = localize.T("tui.edit.secret_placeholder")
	ed.period.Placeholder = "30"

	return ed
}

func (m *tuiModel) startEdit() tea.Cmd {
	if len(m.rows) == 0 || m.rows[m.cursor].item == nil {
		return nil
	}

	ed := newFormState(m.rows[m.cursor].item, &m.theme)
	m.screen = screenEdit
	m.edit = ed
	m.edit.setFocus(editFieldIssuer)

	return m.edit.issuer.Focus()
}

func (m *tuiModel) startAdd() tea.Cmd {
	entry := m.settings.defaults
	if entry.Algorithm == "" {
		entry.Algorithm = account.AlgoSHA1
	}

	if entry.Digits == 0 {
		entry.Digits = account.DefaultDigits
	}

	if entry.Period == 0 {
		entry.Period = account.DefaultPeriod
	}

	var (
		fromClip bool
		clipErr  error
	)

	if m.readEnrollClip != nil {
		var clipEntry *account.Entry

		clipEntry, clipErr = m.readEnrollClip()
		if clipEntry != nil {
			applyParsedEntry(&entry, clipEntry)

			fromClip = true
		}
	}

	ed := newFormState(&entry, &m.theme)
	ed.creating = true
	ed.fromClipboard = fromClip

	if clipErr != nil && !errors.Is(clipErr, otpauth.ErrClipboardEmpty) &&
		!errors.Is(clipErr, otpauth.ErrClipboardInit) {
		ed.err = clipErr.Error()
	}

	m.screen = screenEdit
	m.edit = ed

	focus := editFieldIssuer
	if ed.issuer.Value() != "" && ed.secret.Value() == "" {
		focus = editFieldSecret
	}

	m.edit.setFocus(focus)

	return m.edit.activeInput().Focus()
}

func editInputWidthFor(cardWidth int) int {
	const cardBorderWidth = 2

	return max(1, cardWidth-editLabelWidth-2*editCardPadX-cardBorderWidth)
}

func (e *editState) resize(termWidth int) {
	cardWidth := min(editCardWidth, max(1, termWidth-editCardBorderPad))
	w := editInputWidthFor(cardWidth)

	for _, in := range []*textinput.Model{&e.issuer, &e.account, &e.secret, &e.period} {
		in.SetWidth(w)
		in.SetCursor(in.Position())
	}
}

func (e *editState) setFocus(idx int) {
	e.focus = idx
	e.issuer.Blur()
	e.account.Blur()
	e.secret.Blur()
	e.period.Blur()

	switch idx {
	case editFieldIssuer:
		e.issuer.Focus()
	case editFieldAccount:
		e.account.Focus()
	case editFieldSecret:
		e.secret.Focus()
	case editFieldPeriod:
		e.period.Focus()
	}
}

func (e *editState) activeInput() *textinput.Model {
	switch e.focus {
	case editFieldIssuer:
		return &e.issuer
	case editFieldAccount:
		return &e.account
	case editFieldSecret:
		return &e.secret
	case editFieldPeriod:
		return &e.period
	default:
		return nil
	}
}

func (e *editState) cycleSelector(step int) {
	switch e.focus {
	case editFieldAlgorithm:
		e.algoIdx = (e.algoIdx + step + len(editAlgorithms)) % len(editAlgorithms)
	case editFieldDigits:
		e.digitsIdx = (e.digitsIdx + step + len(editDigits)) % len(editDigits)
	}
}

func (e *editState) sensitiveChanged() bool {
	period, err := strconv.Atoi(strings.TrimSpace(e.period.Value()))
	if err != nil {
		return true
	}

	return otp.NormalizeSecret(e.secret.Value()) != e.origSecret ||
		editAlgorithms[e.algoIdx] != e.origAlgo ||
		editDigits[e.digitsIdx] != e.origDigits ||
		period != e.origPeriod
}

func (e *editState) sensitiveFocused() bool {
	return e.focus >= editFieldSecret
}

func (e *editState) toggleSecret() {
	e.showSecret = !e.showSecret
	if e.showSecret {
		e.secret.EchoMode = textinput.EchoNormal
	} else {
		e.secret.EchoMode = textinput.EchoPassword
	}
}

func (m *tuiModel) editKey(msg tea.KeyPressMsg) tea.Cmd {
	ed := m.edit
	if ed == nil {
		m.screen = screenList
		return nil
	}

	switch msg.String() {
	case keyEsc:
		m.screen = screenList
		m.edit = nil

		return nil
	case keyEnter:
		m.submitEdit()
		return nil
	case "tab", keyDown, "ctrl+n":
		ed.err = ""
		ed.confirmSensitive = false
		ed.setFocus((ed.focus + 1) % editFieldCount)

		return nil
	case "shift+tab", keyUp, "ctrl+p":
		ed.err = ""
		ed.confirmSensitive = false
		ed.setFocus((ed.focus - 1 + editFieldCount) % editFieldCount)

		return nil
	case "ctrl+r":
		ed.toggleSecret()
		return nil
	case editSelectorLeftKey, "h":
		if ed.focus == editFieldAlgorithm || ed.focus == editFieldDigits {
			ed.err = ""
			ed.confirmSensitive = false
			ed.cycleSelector(-1)

			return nil
		}
	case "right", "l", " ":
		if ed.focus == editFieldAlgorithm || ed.focus == editFieldDigits {
			ed.err = ""
			ed.confirmSensitive = false
			ed.cycleSelector(1)

			return nil
		}
	}

	in := ed.activeInput()
	if in == nil {
		return nil
	}

	ed.err = ""
	ed.confirmSensitive = false

	// Consume clipboard pastes synchronously on the initiating field so focus changes
	// cannot deliver a secret into Issuer or Account.
	if key.Matches(msg, in.KeyMap.Paste) {
		*in, _ = in.Update(textinput.Paste())
		return nil
	}

	var cmd tea.Cmd

	*in, cmd = in.Update(msg)

	return cmd
}

func (m *tuiModel) editPaste(msg tea.Msg) tea.Cmd {
	if m.edit == nil {
		return nil
	}

	in := m.edit.activeInput()
	if in == nil {
		return nil
	}

	m.edit.err = ""
	m.edit.confirmSensitive = false

	var cmd tea.Cmd

	*in, cmd = in.Update(msg)

	return cmd
}

func (m *tuiModel) submitEdit() {
	ed := m.edit
	if ed == nil {
		return
	}

	issuer := strings.TrimSpace(ed.issuer.Value())
	acct := strings.TrimSpace(ed.account.Value())
	secret := ed.secret.Value()

	if issuer == "" {
		ed.err = localize.T("tui.edit.issuer_empty")
		ed.setFocus(editFieldIssuer)

		return
	}

	if err := account.ValidateLabelLength(issuer, acct); err != nil {
		ed.err = err.Error()
		return
	}

	period, err := strconv.Atoi(strings.TrimSpace(ed.period.Value()))
	if err != nil {
		ed.err = localize.T("tui.edit.period_invalid")
		ed.setFocus(editFieldPeriod)

		return
	}

	digits := editDigits[ed.digitsIdx]
	algo := editAlgorithms[ed.algoIdx]

	if err := otp.ValidateParams(secret, period, digits); err != nil {
		ed.err = err.Error()
		return
	}

	if !ed.creating && ed.sensitiveChanged() && !ed.confirmSensitive {
		ed.confirmSensitive = true
		return
	}

	if m.unlocked == nil {
		ed.err = vault.ErrItemNotFound.Error()
		return
	}

	if ed.creating {
		candidate := account.Entry{
			Issuer:    issuer,
			Account:   acct,
			Secret:    otp.NormalizeSecret(secret),
			Algorithm: algo,
			Digits:    digits,
			Period:    period,
		}
		if err := m.unlocked.Add(candidate, false); err != nil {
			ed.err = err.Error()
			return
		}

		m.finishAccountChange(candidate.Label(), "✓ Added ")

		return
	}

	oldItem, ok := m.unlocked.Get(ed.target)
	if !ok {
		ed.err = vault.ErrItemNotFound.Error()
		return
	}

	candidate := oldItem
	candidate.Issuer = issuer
	candidate.Account = acct
	candidate.Secret = otp.NormalizeSecret(secret)
	candidate.Algorithm = algo
	candidate.Digits = digits
	candidate.Period = period

	updated, err := m.unlocked.Update(ed.target, candidate)
	if err != nil {
		ed.err = err.Error()
		ed.confirmSensitive = false

		return
	}

	m.finishAccountChange(updated.Label(), "✓ Updated ")
}

func (m *tuiModel) finishAccountChange(keepLabel, toastPrefix string) {
	m.copyGen++
	m.clearPendingCopy()
	m.accounts = m.unlocked.List()
	m.clearCodeCache()
	m.recomputePeriods()
	m.screen = screenList
	m.edit = nil
	m.confirmDelete = nil
	m.rebuild(keepLabel)
	m.notify(toastPrefix + keepLabel)
}

func (m *tuiModel) editView() string {
	ed := m.edit
	if ed == nil {
		return ""
	}

	t := m.theme
	cardWidth := min(editCardWidth, max(1, m.width-editCardBorderPad))
	ed.resize(m.width)

	labelStyle := func(idx int) lipgloss.Style {
		if ed.focus == idx {
			return t.accent.Background(t.panel).Bold(true).Width(editLabelWidth)
		}

		return t.dim.Background(t.panel).Width(editLabelWidth)
	}

	renderSelector := func(idx int, value string) string {
		if ed.focus == idx {
			return t.accent.Background(t.panel).Render("◀ ") +
				t.text.Background(t.panel).Render(value) +
				t.accent.Background(t.panel).Render(" ▶")
		}

		return t.body.Background(t.panel).Render(value)
	}

	toggleAction := localize.T("tui.edit.show")
	if ed.showSecret {
		toggleAction = localize.T("tui.edit.hide")
	}

	shortcut := func(k, desc string) string {
		return t.accent.Background(t.panel).
			Render(k) +
			" " + t.body.Background(t.panel).
			Render(desc)
	}
	sep := t.dim.Background(t.panel).Render(" · ")

	title := localize.T("tui.edit.title")
	subtitle := ed.target
	otpHeader := t.dim.Background(t.panel).Render(localize.T("tui.edit.otp_settings"))

	if ed.creating {
		title = "Add Account"
		subtitle = ""

		if ed.fromClipboard {
			subtitle = "From clipboard — review before saving"
		}
	} else if ed.sensitiveFocused() || ed.sensitiveChanged() {
		otpHeader = t.warn.Background(t.panel).
			Render(localize.T("tui.edit.otp_warning"))
	}

	rows := []string{
		t.text.Background(t.panel).Render(title),
	}
	if subtitle != "" {
		rows = append(rows, t.dim.Background(t.panel).Render(subtitle))
	}

	rows = append(rows,
		"",
		labelStyle(editFieldIssuer).Render(localize.T("tui.edit.issuer"))+ed.issuer.View(),
		labelStyle(editFieldAccount).Render(localize.T("tui.edit.account"))+ed.account.View(),
		"",
		otpHeader,
		labelStyle(editFieldSecret).Render(localize.T("tui.edit.secret"))+ed.secret.View(),
		labelStyle(editFieldAlgorithm).Render(localize.T("tui.edit.algorithm"))+
			renderSelector(editFieldAlgorithm, string(editAlgorithms[ed.algoIdx])),
		labelStyle(editFieldDigits).Render(localize.T("tui.edit.digits"))+
			renderSelector(editFieldDigits, strconv.Itoa(editDigits[ed.digitsIdx])),
		labelStyle(editFieldPeriod).Render(localize.T("tui.edit.period"))+ed.period.View(),
		"",
		shortcut(
			"tab/↑↓",
			localize.T("tui.help.move"),
		)+sep+shortcut(
			"←/→",
			localize.T("tui.edit.select"),
		)+sep+
			shortcut(
				"ctrl+r",
				toggleAction,
			),
		shortcut(
			"⏎",
			localize.T("tui.edit.save"),
		)+sep+shortcut(
			"esc",
			localize.T("tui.edit.cancel"),
		),
	)

	if !ed.creating && ed.confirmSensitive {
		rows = append(
			rows,
			"",
			t.warn.Background(t.panel).Render(localize.T("tui.edit.confirm_sensitive")),
		)
	}

	if ed.err != "" {
		rows = append(rows, "", t.body.Background(t.panel).Foreground(t.urgent).Render(ed.err))
	}

	const borderLines = 2

	padY := 1
	if len(rows)+2*padY+borderLines > m.height {
		padY = 0
	}

	if len(rows)+borderLines > m.height {
		compact := make([]string, 0, len(rows))
		for _, r := range rows {
			if r != "" {
				compact = append(compact, r)
			}
		}

		rows = compact
	}

	if len(rows)+borderLines > m.height {
		return m.tooSmallView()
	}

	card := lipgloss.NewStyle().
		Background(t.panel).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.accentColor).
		Padding(padY, editCardPadX).
		Width(cardWidth).
		Render(strings.Join(rows, "\n"))

	return lipgloss.NewStyle().
		MaxWidth(m.width).
		MaxHeight(m.height).
		Render(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card))
}

type deleteState struct {
	label string
	err   string
}

func (m *tuiModel) startDelete() tea.Cmd {
	if len(m.rows) == 0 || m.rows[m.cursor].item == nil {
		return nil
	}

	m.screen = screenDelete
	m.confirmDelete = &deleteState{label: m.rows[m.cursor].item.Label()}

	return nil
}

func (m *tuiModel) adjacentLabelAfterDelete(label string) string {
	for i := m.cursor + 1; i < len(m.rows); i++ {
		if m.rows[i].item != nil && m.rows[i].item.Label() != label {
			return m.rows[i].item.Label()
		}
	}

	for i := m.cursor - 1; i >= 0; i-- {
		if m.rows[i].item != nil && m.rows[i].item.Label() != label {
			return m.rows[i].item.Label()
		}
	}

	return ""
}

func (m *tuiModel) deleteKey(msg tea.KeyPressMsg) tea.Cmd {
	del := m.confirmDelete
	if del == nil {
		m.screen = screenList
		return nil
	}

	switch msg.String() {
	case keyEsc, "n", "q":
		m.screen = screenList
		m.confirmDelete = nil
	case "y", keyEnter:
		if m.unlocked == nil {
			del.err = vault.ErrItemNotFound.Error()
			return nil
		}

		if err := m.unlocked.Remove(del.label); err != nil {
			del.err = err.Error()
			return nil
		}

		keep := m.adjacentLabelAfterDelete(del.label)
		label := del.label
		m.copyGen++
		m.clearPendingCopy()
		m.accounts = m.unlocked.List()
		m.clearCodeCache()
		m.recomputePeriods()
		m.screen = screenList
		m.confirmDelete = nil
		m.rebuild(keep)
		m.notify("✓ Removed " + label)
	}

	return nil
}

func (m *tuiModel) deleteView() string {
	del := m.confirmDelete
	if del == nil {
		return ""
	}

	t := m.theme
	cardWidth := min(editCardWidth, max(1, m.width-editCardBorderPad))

	shortcut := func(k, desc string) string {
		return t.accent.Background(t.panel).Render(k) +
			" " + t.body.Background(t.panel).Render(desc)
	}
	sep := t.dim.Background(t.panel).Render(" · ")

	rows := []string{
		t.text.Background(t.panel).Render("Remove authenticator '" + del.label + "'?"),
		t.dim.Background(t.panel).Render("This cannot be undone."),
		"",
		shortcut("y/⏎", "delete") + sep + shortcut("esc/n", localize.T("tui.edit.cancel")),
	}

	if del.err != "" {
		rows = append(rows, "", t.body.Background(t.panel).Foreground(t.urgent).Render(del.err))
	}

	renderCard := func(lines []string, padY int) string {
		return lipgloss.NewStyle().
			Background(t.panel).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.urgent).
			Padding(padY, editCardPadX).
			Width(cardWidth).
			Render(strings.Join(lines, "\n"))
	}

	card := renderCard(rows, 1)
	if lipgloss.Height(card) > m.height {
		card = renderCard(rows, 0)
	}

	if lipgloss.Height(card) > m.height {
		compact := make([]string, 0, len(rows))
		for _, r := range rows {
			if r != "" {
				compact = append(compact, r)
			}
		}

		card = renderCard(compact, 0)
	}

	if lipgloss.Height(card) > m.height {
		return m.tooSmallView()
	}

	return lipgloss.NewStyle().
		MaxWidth(m.width).
		MaxHeight(m.height).
		Render(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card))
}
