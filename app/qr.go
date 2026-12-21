package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/makiuchi-d/gozxing"
	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otpauth"
	"github.com/ayoisaiah/fob/internal/vault"
)

var (
	errQRUsage = apperr.WithExitCode(
		exitUsage,
		errors.New("specify an authenticator to display (e.g. 'fob qr github:work')"),
	)
	errQRNotTTY = apperr.WithExitCode(
		exitUsage,
		errors.New("refusing to write QR code secret to a non-terminal output (use --force)"),
	)
)

func newQRCmd() *cli.Command {
	return &cli.Command{
		Name:      "qr",
		Category:  categoryAccounts,
		Usage:     "Display a QR code for an authenticator",
		ArgsUsage: "<issuer>[:<account>]",
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  flagForceName,
				Usage: "Allow writing QR code output to a non-terminal",
			},
		},
		Action: qrAction,
	}
}

func qrAction(_ context.Context, cmd *cli.Command) error {
	query := strings.TrimSpace(cmd.Args().First())
	if cmd.Args().Len() != 1 || query == "" {
		return errQRUsage
	}

	outFile, isFile := cmd.Writer.(*os.File)
	isTTY := isFile && isTerminal(outFile)
	force := cmd.Bool(flagForceName)

	if !isTTY && !force {
		return errQRNotTTY
	}

	return withVault(cmd, false, func(cfg *config.Config, v *vault.Vault) error {
		target, err := resolveTargetItem(v, query)
		if err != nil {
			return err
		}

		matrix, err := otpauth.EncodeQRMatrix(otpauth.FormatURI(&target))
		if err != nil {
			return err
		}

		state := newQRState(target.Label(), qrLines(matrix))
		if isTTY {
			return runQRViewer(state, cfg.Theme, outFile)
		}

		t := reportTheme()
		fmt.Fprintln(
			reportWriter(cmd.Writer),
			renderQRCard(state.label, state.lines, "", &t),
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

func newQRState(label string, lines []string) *qrState {
	qrWidth := 0
	if len(lines) > 0 {
		qrWidth = len([]rune(lines[0]))
	}

	return &qrState{
		label:  label,
		lines:  lines,
		width:  qrWidth,
		height: len(lines),
	}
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

	m.screen = screenQR
	m.qr = newQRState(item.Label(), qrLines(matrix))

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

func renderQRView(state *qrState, t *theme, width, height int, footer, smallFooter string) string {
	const (
		borderPadX = 4
		chromeRows = 6
		cardPadX   = 2
	)

	if state.width+borderPadX > width || state.height+chromeRows > height {
		msg := fmt.Sprintf(
			"Terminal too small for QR code (need %dx%d, have %dx%d)",
			state.width+borderPadX,
			state.height+chromeRows,
			width,
			height,
		)
		card := lipgloss.NewStyle().
			Background(t.panel).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.accentColor).
			Padding(1, cardPadX).
			Render(t.text.Background(t.panel).Render(state.label) + "\n\n" +
				t.body.Background(t.panel).Render(msg) + "\n\n" +
				t.dim.Background(t.panel).Render(smallFooter))

		return lipgloss.NewStyle().
			MaxWidth(width).
			MaxHeight(height).
			Render(lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, card))
	}

	card := renderQRCard(state.label, state.lines, footer, t)

	return lipgloss.NewStyle().
		MaxWidth(width).
		MaxHeight(height).
		Render(lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, card))
}

func (m *tuiModel) qrView() string {
	state := m.qr
	if state == nil {
		return ""
	}

	t := m.theme
	shortcut := func(k, desc string) string {
		return t.accent.Background(t.panel).
			Render(k) +
			" " + t.body.Background(t.panel).
			Render(desc)
	}
	sep := t.dim.Background(t.panel).Render(" · ")
	footer := shortcut("esc/Q", "close") + sep + shortcut("l", localize.T("tui.help.lock"))

	return renderQRView(state, &t, m.width, m.height, footer, "esc/Q close · l lock")
}

type qrViewerModel struct {
	state     *qrState
	theme     theme
	themeMode string
	width     int
	height    int
}

func newQRViewerModel(state *qrState, themeMode string, out *os.File) *qrViewerModel {
	isDark := true

	switch themeMode {
	case config.ThemeLight:
		isDark = false
	case config.ThemeDark:
		isDark = true
	default:
		if out != nil && isTerminal(os.Stdin) && isTerminal(out) {
			isDark = lipgloss.HasDarkBackground(os.Stdin, out)
		}
	}

	return &qrViewerModel{
		state:     state,
		theme:     newTheme(isDark),
		themeMode: themeMode,
		width:     defaultTermWidth,
		height:    defaultTermHeight,
	}
}

func (m *qrViewerModel) Init() tea.Cmd {
	if m.themeMode == "" || m.themeMode == config.ThemeAuto {
		return tea.RequestBackgroundColor
	}

	return nil
}

//nolint:ireturn // Implements tea.Model.
func (m *qrViewerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		if m.themeMode == "" || m.themeMode == config.ThemeAuto {
			m.theme = newTheme(msg.IsDark())
		}
	case tea.KeyPressMsg:
		return m, tea.Quit
	}

	return m, nil
}

func (m *qrViewerModel) View() tea.View {
	t := m.theme
	footer := t.dim.Background(t.panel).Render("press any key to close")
	content := renderQRView(m.state, &t, m.width, m.height, footer, "press any key to close")

	v := tea.NewView(content)
	v.AltScreen = true

	return v
}

func runQRViewer(state *qrState, themeMode string, out *os.File) error {
	m := newQRViewerModel(state, themeMode, out)
	if _, err := tea.NewProgram(m).Run(); err != nil {
		return err
	}

	return nil
}
