package app

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/nicksnyder/go-i18n/v2/i18n"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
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
	editAlgorithms = []config.Algorithm{config.AlgoSHA1, config.AlgoSHA256, config.AlgoSHA512}
	editDigits     = []int{6, 7, 8}
)

type editState struct {
	target           string
	origSecret       string
	origAlgo         config.Algorithm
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
}

func newEditInput(value string) textinput.Model {
	in := newPanelInput("")
	in.SetWidth(editInputWidth)
	in.SetValue(value)
	in.CursorEnd()

	return in
}

func (m *tuiModel) startEdit() tea.Cmd {
	if len(m.rows) == 0 || m.rows[m.cursor].item == nil {
		return nil
	}

	it := m.rows[m.cursor].item

	algoIdx := max(0, slices.Index(editAlgorithms, it.Algorithm))
	digitsIdx := max(0, slices.Index(editDigits, it.Digits))

	period := it.Period
	if period <= 0 {
		period = defaultTOTPPeriod
	}

	secret := newEditInput(it.Secret)
	secret.EchoMode = textinput.EchoPassword
	secret.EchoCharacter = '•'

	ed := &editState{
		target:     it.Label(),
		origSecret: it.Secret,
		origAlgo:   it.Algorithm,
		origDigits: it.Digits,
		origPeriod: period,
		issuer:     newEditInput(it.Issuer),
		account:    newEditInput(it.Account),
		secret:     secret,
		period:     newEditInput(strconv.Itoa(period)),
		algoIdx:    algoIdx,
		digitsIdx:  digitsIdx,
	}
	ed.period.CharLimit = editPeriodMaxLen
	ed.issuer.Placeholder = localize.T("tui.edit.issuer_placeholder")
	ed.account.Placeholder = localize.T("tui.edit.account_placeholder")
	ed.secret.Placeholder = localize.T("tui.edit.secret_placeholder")
	ed.period.Placeholder = "30"

	m.editing = true
	m.edit = ed
	m.edit.setFocus(editFieldIssuer)

	return m.edit.issuer.Focus()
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
		m.editing = false
		return nil
	}

	switch msg.String() {
	case keyEsc:
		m.editing = false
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
	account := strings.TrimSpace(ed.account.Value())
	secret := ed.secret.Value()

	if issuer == "" {
		ed.err = localize.T("tui.edit.issuer_empty")
		ed.setFocus(editFieldIssuer)

		return
	}

	if err := config.ValidateLabelLength(issuer, account); err != nil {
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

	if ed.sensitiveChanged() && !ed.confirmSensitive {
		ed.confirmSensitive = true
		return
	}

	normalizedSecret := otp.NormalizeSecret(secret)

	var updated vault.Item

	if m.unlocked != nil {
		oldItem, ok := m.unlocked.Get(ed.target)
		if !ok {
			ed.err = vault.ErrItemNotFound.Error()
			return
		}

		candidate := oldItem
		candidate.Issuer = issuer
		candidate.Account = account
		candidate.Secret = normalizedSecret
		candidate.Algorithm = algo
		candidate.Digits = digits
		candidate.Period = period

		saved, err := m.unlocked.UpdateItem(ed.target, &candidate)
		if err != nil {
			ed.err = err.Error()
			ed.confirmSensitive = false

			return
		}

		updated = saved
		m.accounts = m.unlocked.List()
	} else {
		pinOrder := 0

		for i := range m.accounts {
			if m.accounts[i].Label() == ed.target {
				pinOrder = m.accounts[i].PinOrder
				break
			}
		}

		candidate := vault.Item{
			Issuer:    issuer,
			Account:   account,
			Secret:    normalizedSecret,
			Algorithm: algo,
			Type:      config.TypeTOTP,
			Digits:    digits,
			Period:    period,
			PinOrder:  pinOrder,
			Pinned:    m.pinned[ed.target],
		}
		if err := m.applyInMemoryEdit(ed.target, &candidate); err != nil {
			ed.err = err.Error()
			ed.confirmSensitive = false

			return
		}

		updated = candidate
	}

	newLabel := updated.Label()
	if m.pinned[ed.target] && newLabel != ed.target {
		delete(m.pinned, ed.target)
		m.pinned[newLabel] = true
	}

	m.recomputePeriods()
	m.editing = false
	m.edit = nil
	m.rebuild(newLabel)
	m.notify("✓ Updated " + newLabel)
}

func (m *tuiModel) applyInMemoryEdit(oldLabel string, updated *vault.Item) error {
	newLabel := updated.Label()

	for i := range m.accounts {
		other := &m.accounts[i]
		if other.Label() == oldLabel {
			continue
		}

		if newLabel != oldLabel && other.Label() == newLabel {
			return errors.New(localize.TWithOpts(&i18n.LocalizeConfig{
				MessageID:    "tui.edit.duplicate_label",
				TemplateData: map[string]string{templateLabel: newLabel},
			}))
		}

		if updated.Secret == otp.NormalizeSecret(other.Secret) {
			return errors.New(localize.TWithOpts(&i18n.LocalizeConfig{
				MessageID:    "tui.edit.duplicate_secret",
				TemplateData: map[string]string{templateLabel: other.Label()},
			}))
		}
	}

	for i := range m.accounts {
		if m.accounts[i].Label() == oldLabel {
			updated.CreatedAt = m.accounts[i].CreatedAt
			m.accounts[i] = *updated

			return nil
		}
	}

	return vault.ErrItemNotFound
}

func (m *tuiModel) editView() string {
	ed := m.edit
	if ed == nil {
		return ""
	}

	cardWidth := min(editCardWidth, max(1, m.width-editCardBorderPad))

	labelStyle := func(idx int) lipgloss.Style {
		if ed.focus == idx {
			return accent.Background(panel).Bold(true).Width(editLabelWidth)
		}

		return dim.Background(panel).Width(editLabelWidth)
	}

	renderSelector := func(idx int, value string) string {
		if ed.focus == idx {
			return accent.Background(panel).Render("◀ ") +
				primary.Background(panel).Render(value) +
				accent.Background(panel).Render(" ▶")
		}

		return body.Background(panel).Render(value)
	}

	toggleAction := localize.T("tui.edit.show")
	if ed.showSecret {
		toggleAction = localize.T("tui.edit.hide")
	}

	shortcut := func(k, desc string) string {
		return accent.Background(panel).Render(k) + " " + body.Background(panel).Render(desc)
	}
	sep := dim.Background(panel).Render(" · ")

	otpHeader := dim.Background(panel).Render(localize.T("tui.edit.otp_settings"))
	if ed.sensitiveFocused() || ed.sensitiveChanged() {
		otpHeader = yellow.Background(panel).
			Render(localize.T("tui.edit.otp_warning"))
	}

	rows := []string{
		primary.Background(panel).Render(localize.T("tui.edit.title")),
		dim.Background(panel).Render(ed.target),
		"",
		labelStyle(editFieldIssuer).Render(localize.T("tui.edit.issuer")) + ed.issuer.View(),
		labelStyle(editFieldAccount).Render(localize.T("tui.edit.account")) + ed.account.View(),
		"",
		otpHeader,
		labelStyle(editFieldSecret).Render(localize.T("tui.edit.secret")) + ed.secret.View(),
		labelStyle(editFieldAlgorithm).Render(localize.T("tui.edit.algorithm")) +
			renderSelector(editFieldAlgorithm, string(editAlgorithms[ed.algoIdx])),
		labelStyle(editFieldDigits).Render(localize.T("tui.edit.digits")) +
			renderSelector(editFieldDigits, strconv.Itoa(editDigits[ed.digitsIdx])),
		labelStyle(editFieldPeriod).Render(localize.T("tui.edit.period")) + ed.period.View(),
		"",
		shortcut(
			"tab/↑↓",
			localize.T("tui.help.move"),
		) + sep + shortcut(
			"←/→",
			localize.T("tui.edit.select"),
		) + sep +
			shortcut(
				"ctrl+r",
				toggleAction,
			),
		shortcut(
			"⏎",
			localize.T("tui.edit.save"),
		) + sep + shortcut(
			"esc",
			localize.T("tui.edit.cancel"),
		),
	}

	if ed.confirmSensitive {
		rows = append(
			rows,
			"",
			yellow.Background(panel).Render(localize.T("tui.edit.confirm_sensitive")),
		)
	}

	if ed.err != "" {
		rows = append(rows, "", body.Background(panel).Foreground(red).Render(ed.err))
	}

	card := lipgloss.NewStyle().
		Background(panel).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#a78bfa")).
		Padding(1, editCardPadX).
		Width(cardWidth).
		Render(strings.Join(rows, "\n"))

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card)
}
