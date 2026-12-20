package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/makiuchi-d/gozxing"
	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otpauth"
	"github.com/ayoisaiah/fob/internal/vault"
)

var errQRUsage = errors.New("specify an authenticator to display (e.g. 'fob qr github:work')")

var qrCmd = cli.Command{
	Name:      "qr",
	Usage:     "Display a QR code for an authenticator",
	ArgsUsage: "<issuer>[:<account>]",
	Action:    qrAction,
}

func qrAction(_ context.Context, cmd *cli.Command) error {
	query := strings.TrimSpace(cmd.Args().First())
	if query == "" {
		return errQRUsage
	}

	return withVault(cmd, false, func(_ *config.Config, v *vault.Vault) error {
		target, err := resolveTargetItem(v, query)
		if err != nil {
			return err
		}

		matrix, err := otpauth.EncodeQRMatrix(otpauth.FormatURI(&target))
		if err != nil {
			return err
		}

		t := reportTheme()
		fmt.Fprintln(
			reportWriter(cmd.Writer),
			renderQRCard(target.Label(), qrLines(matrix), "", &t),
		)

		return nil
	})
}

func qrLines(matrix *gozxing.BitMatrix) []string {
	rendered := strings.TrimSuffix(otpauth.RenderTerminalQR(matrix), "\n")
	return strings.Split(rendered, "\n")
}

func renderQRCard(label string, lines []string, footer string, t *theme) string {
	const cardPadX = 2

	qrStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#000000")).
		Background(lipgloss.Color("#ffffff"))

	var b strings.Builder

	for i, line := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}

		b.WriteString(qrStyle.Render(line))
	}

	parts := []string{
		t.text.Background(t.panel).Render(label),
		"",
		b.String(),
	}
	if footer != "" {
		parts = append(parts, "", footer)
	}

	return lipgloss.NewStyle().
		Background(t.panel).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.accentColor).
		Padding(1, cardPadX).
		AlignHorizontal(lipgloss.Center).
		Render(strings.Join(parts, "\n"))
}

type qrState struct {
	label  string
	lines  []string
	width  int
	height int
}

func (m *tuiModel) openQR() tea.Cmd {
	if len(m.rows) == 0 || m.rows[m.cursor].item == nil {
		return nil
	}

	item := m.rows[m.cursor].item

	matrix, err := otpauth.EncodeQRMatrix(otpauth.FormatURI(item))
	if err != nil {
		m.notify("Could not generate QR code")
		return nil
	}

	lines := qrLines(matrix)

	qrWidth := 0
	if len(lines) > 0 {
		qrWidth = len([]rune(lines[0]))
	}

	m.screen = screenQR
	m.qr = &qrState{
		label:  item.Label(),
		lines:  lines,
		width:  qrWidth,
		height: len(lines),
	}

	return nil
}

func (m *tuiModel) qrKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, keys.lock):
		m.lock()
	case msg.String() == keyEsc || msg.String() == "q" || msg.String() == "Q" || msg.String() == keyEnter:
		m.screen = screenList
		m.qr = nil
	}

	return nil
}

func (m *tuiModel) qrView() string {
	state := m.qr
	if state == nil {
		return ""
	}

	const (
		borderPadX = 4
		chromeRows = 6
		cardPadX   = 2
	)

	t := m.theme
	if state.width+borderPadX > m.width || state.height+chromeRows > m.height {
		msg := fmt.Sprintf(
			"Terminal too small for QR code (need %dx%d, have %dx%d)",
			state.width+borderPadX,
			state.height+chromeRows,
			m.width,
			m.height,
		)
		card := lipgloss.NewStyle().
			Background(t.panel).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.accentColor).
			Padding(1, cardPadX).
			Render(t.text.Background(t.panel).Render(state.label) + "\n\n" +
				t.body.Background(t.panel).Render(msg) + "\n\n" +
				t.dim.Background(t.panel).Render("esc/Q close · l lock"))

		return lipgloss.NewStyle().
			MaxWidth(m.width).
			MaxHeight(m.height).
			Render(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card))
	}

	shortcut := func(k, desc string) string {
		return t.accent.Background(t.panel).
			Render(k) +
			" " + t.body.Background(t.panel).
			Render(desc)
	}
	sep := t.dim.Background(t.panel).Render(" · ")
	footer := shortcut("esc/Q", "close") + sep + shortcut("l", localize.T("tui.help.lock"))

	card := renderQRCard(state.label, state.lines, footer, &t)

	return lipgloss.NewStyle().
		MaxWidth(m.width).
		MaxHeight(m.height).
		Render(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, card))
}
