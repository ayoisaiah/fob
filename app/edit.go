package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/otpauth"
	"github.com/ayoisaiah/fob/internal/vault"
)

func newEditCmd() *cli.Command {
	return &cli.Command{
		Name:      "edit",
		Category:  categoryAccounts,
		Usage:     "Change an authenticator's OTP settings",
		ArgsUsage: "<query>",
		Flags:     append(otpFlags(), newYesFlag()),
		Action:    editAction,
	}
}

func editAction(_ context.Context, cmd *cli.Command) error {
	query := strings.TrimSpace(cmd.Args().First())
	if cmd.Args().Len() != 1 || query == "" ||
		!slices.ContainsFunc(
			[]string{"type", "counter", "pin", "digits", "period", "algo"},
			cmd.IsSet,
		) {
		return apperr.WithExitCode(
			exitUsage,
			errors.New("specify one authenticator and at least one OTP setting"),
		)
	}

	return withVault(cmd, false, func(_ *config.Config, v *vault.Vault) error {
		item, err := resolveTargetItem(v, query)
		if err != nil {
			return err
		}

		if err := applyOTPFlags(cmd, &item); err != nil {
			return err
		}

		if err := item.Normalize(); err != nil {
			return err
		}

		if !cmd.Bool(flagYesName) {
			ok, err := confirm(
				cmd.ErrWriter,
				"Change OTP settings for "+item.Label()+"?",
				localize.T("tui.edit.otp_warning"),
				"Save",
				apperr.WithExitCode(exitUsage, errors.New("non-interactive edits require --yes")),
			)
			if err != nil {
				return err
			}

			if !ok {
				return apperr.WithExitCode(exitCancelled, errors.New("edit cancelled"))
			}
		}

		if _, err := v.Update(item.Label(), item); err != nil {
			return err
		}

		fmt.Fprintln(cmd.ErrWriter, "Updated", item.Label())

		return nil
	})
}

func usesPIN(t account.Type) bool { return t == account.TypeYandex || t == account.TypeMOTP }

func variableAlgorithm(t account.Type) bool {
	return t == account.TypeTOTP || t == account.TypeHOTP
}

func entryForType(original *account.Entry, typ account.Type) account.Entry {
	item := *original
	if typ != original.EffectiveType() {
		if !variableAlgorithm(typ) || !variableAlgorithm(original.EffectiveType()) {
			item.Algorithm = ""
			item.Digits = 0
		}

		item.Type = typ
		item.Period = 0
		item.Counter = 0
		item.PIN = ""
		item.ApplyDefaults()
	}

	return item
}

const (
	editFieldIssuer = iota
	editFieldAccount
	editFieldSecret
	editFieldAlgorithm
	editFieldDigits
	editFieldPeriod
	editFieldType
	editFieldPIN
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
	editTypes = []account.Type{
		account.TypeTOTP,
		account.TypeHOTP,
		account.TypeSteam,
		account.TypeYandex,
		account.TypeMOTP,
	}
	editAlgorithms = []account.Algorithm{account.AlgoSHA1, account.AlgoSHA256, account.AlgoSHA512}
	editDigits     = []int{6, 7, 8}
)

type editState struct {
	err              string
	target           string
	kind             account.Type
	account          textinput.Model
	issuer           textinput.Model
	secret           textinput.Model
	period           textinput.Model
	pin              textinput.Model
	original         account.Entry
	focus            int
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
	secret := newEditInput(it.Secret, t)
	secret.EchoMode = textinput.EchoPassword
	secret.EchoCharacter = '•'

	ed := &editState{
		target:   it.Label(),
		original: *it,
		pin:      newEditInput("", t),
		issuer:   newEditInput(it.Issuer, t),
		account:  newEditInput(it.Account, t),
		secret:   secret,
		period:   newEditInput("", t),
	}
	ed.pin.EchoMode = textinput.EchoPassword
	ed.pin.EchoCharacter = '•'
	ed.setType(it.EffectiveType())
	ed.issuer.Placeholder = localize.T("tui.edit.issuer_placeholder")
	ed.account.Placeholder = localize.T("tui.edit.account_placeholder")
	ed.secret.Placeholder = localize.T("tui.edit.secret_placeholder")

	return ed
}

func (e *editState) setType(typ account.Type) {
	e.kind = typ
	item := entryForType(&e.original, typ)
	e.algoIdx = max(0, slices.Index(editAlgorithms, item.Algorithm))
	e.digitsIdx = max(0, slices.Index(editDigits, item.Digits))
	e.pin.SetValue(item.PIN)

	e.period.CharLimit = 0
	if typ == account.TypeHOTP {
		e.period.Placeholder = "0"
		e.period.SetValue(strconv.FormatUint(item.Counter, 10))
	} else {
		e.period.Placeholder = "30"
		e.period.SetValue(strconv.Itoa(item.Period))
		e.period.CharLimit = editPeriodMaxLen
	}
}

func (e *editState) moveFocus(step int) {
	idx := e.focus
	for {
		idx = (idx + step + editFieldCount) % editFieldCount
		if idx == editFieldPIN && !usesPIN(e.kind) {
			continue
		}

		if idx >= editFieldAlgorithm && idx <= editFieldPeriod && !variableAlgorithm(e.kind) {
			continue
		}

		e.setFocus(idx)

		return
	}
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
	var (
		entry    account.Entry
		fromClip bool
		clipErr  error
	)

	if m.readEnrollClip != nil {
		var clipEntry *account.Entry

		clipEntry, clipErr = m.readEnrollClip()
		if clipEntry != nil {
			entry = *clipEntry

			fromClip = true
		}
	}

	applyEnrollmentDefaults(&entry, &m.settings.defaults)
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

	for _, in := range []*textinput.Model{&e.issuer, &e.account, &e.secret, &e.period, &e.pin} {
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
	e.pin.Blur()

	switch idx {
	case editFieldPIN:
		e.pin.Focus()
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
	case editFieldPIN:
		return &e.pin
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
	case editFieldType:
		e.setType(editTypes[(slices.Index(editTypes, e.kind)+step+len(editTypes))%len(editTypes)])
	case editFieldAlgorithm:
		e.algoIdx = (e.algoIdx + step + len(editAlgorithms)) % len(editAlgorithms)
	case editFieldDigits:
		e.digitsIdx = (e.digitsIdx + step + len(editDigits)) % len(editDigits)
	}
}

func (e *editState) candidate() (account.Entry, error) {
	item := entryForType(&e.original, e.kind)
	item.Issuer = strings.TrimSpace(e.issuer.Value())
	item.Account = strings.TrimSpace(e.account.Value())

	item.Secret = e.secret.Value()
	if variableAlgorithm(e.kind) {
		item.Algorithm = editAlgorithms[e.algoIdx]
		item.Digits = editDigits[e.digitsIdx]
	}

	if usesPIN(e.kind) {
		item.PIN = e.pin.Value()
	}

	switch e.kind {
	case account.TypeHOTP:
		counter, err := strconv.ParseUint(strings.TrimSpace(e.period.Value()), 10, 64)
		if err != nil {
			return item, errors.New("invalid HOTP counter")
		}

		item.Counter = counter
	case account.TypeSteam, account.TypeYandex, account.TypeMOTP:
	// These schemes keep their original or default settings.
	case account.TypeTOTP:
		period, err := strconv.Atoi(strings.TrimSpace(e.period.Value()))
		if err != nil || period <= 0 {
			return item, otp.ErrInvalidPeriod
		}

		item.Period = period
	}

	err := item.Normalize()

	return item, err
}

func (e *editState) sensitiveChanged() bool {
	item, err := e.candidate()

	return err != nil || item.EffectiveType() != e.original.EffectiveType() ||
		item.Secret != e.original.Secret ||
		item.Algorithm != e.original.Algorithm ||
		item.Digits != e.original.Digits ||
		item.Period != e.original.Period ||
		item.Counter != e.original.Counter ||
		item.PIN != e.original.PIN
}

func (e *editState) sensitiveFocused() bool {
	return e.focus >= editFieldSecret
}

func (e *editState) toggleSecret() {
	e.showSecret = !e.showSecret

	mode := textinput.EchoPassword
	if e.showSecret {
		mode = textinput.EchoNormal
	}

	e.secret.EchoMode = mode
	e.pin.EchoMode = mode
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
		ed.moveFocus(1)

		return nil
	case "shift+tab", keyUp, "ctrl+p":
		ed.err = ""
		ed.confirmSensitive = false
		ed.moveFocus(-1)

		return nil
	case "ctrl+r":
		ed.toggleSecret()
		return nil
	case editSelectorLeftKey, "h":
		if ed.activeInput() == nil {
			ed.err = ""
			ed.confirmSensitive = false
			ed.cycleSelector(-1)

			return nil
		}
	case "right", "l", " ":
		if ed.activeInput() == nil {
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

	if strings.TrimSpace(ed.issuer.Value()) == "" {
		ed.err = localize.T("tui.edit.issuer_empty")
		ed.setFocus(editFieldIssuer)

		return
	}

	candidate, err := ed.candidate()
	if err != nil {
		ed.err = err.Error()
		if errors.Is(err, otp.ErrInvalidPeriod) {
			ed.err = localize.T("tui.edit.period_invalid")
			ed.setFocus(editFieldPeriod)
		}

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
		if err := m.unlocked.Add(candidate, false); err != nil {
			ed.err = err.Error()
			return
		}

		m.finishAccountChange(candidate.Label(), "✓ Added ")

		return
	}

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

	item := entryForType(&ed.original, ed.kind)

	algo, digits := string(item.Algorithm), strconv.Itoa(item.Digits)
	if variableAlgorithm(ed.kind) {
		algo = renderSelector(editFieldAlgorithm, string(editAlgorithms[ed.algoIdx]))
		digits = renderSelector(editFieldDigits, strconv.Itoa(editDigits[ed.digitsIdx]))
	}

	label := localize.T("tui.edit.period")
	if ed.kind == account.TypeHOTP {
		label = localize.T("tui.detail.counter")
	}

	periodVal := ed.period.View()
	if !variableAlgorithm(ed.kind) {
		periodVal = strconv.Itoa(item.Period) + "s"
	}

	period := labelStyle(editFieldPeriod).Render(label) + periodVal

	rows = append(
		rows,
		"",
		labelStyle(editFieldIssuer).Render(localize.T("tui.edit.issuer"))+ed.issuer.View(),
		labelStyle(editFieldAccount).Render(localize.T("tui.edit.account"))+ed.account.View(),
		"",
		otpHeader,
		labelStyle(editFieldSecret).Render(localize.T("tui.edit.secret"))+ed.secret.View(),
		labelStyle(editFieldAlgorithm).Render(localize.T("tui.edit.algorithm"))+algo,
		labelStyle(editFieldDigits).Render(localize.T("tui.edit.digits"))+digits,
		period,
		labelStyle(
			editFieldType,
		).Render(localize.T("tui.detail.type"))+
			renderSelector(
				editFieldType,
				strings.ToUpper(string(ed.kind)),
			),
	)
	if usesPIN(ed.kind) {
		rows = append(rows, labelStyle(editFieldPIN).Render("PIN")+ed.pin.View())
	}

	rows = append(rows, "",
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
