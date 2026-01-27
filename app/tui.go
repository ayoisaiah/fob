package app

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/urfave/cli/v3"
)

const (
	widthName    = 10
	widthAccount = 20
	widthCode    = 10
	widthBar     = 12
	widthTimer   = 4
)

var (
	docStyle      = lipgloss.NewStyle().Margin(1, 2)
	styleSelected = lipgloss.NewStyle().
			Foreground(lipgloss.Color("212")).
			Bold(true)
	// Pink
	styleNormal = lipgloss.NewStyle().
			Foreground(lipgloss.Color("252"))
	// White
	styleDim = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))
	// Gray
	styleCode = lipgloss.NewStyle().
			Foreground(lipgloss.Color("42")).
			Bold(true)
	// Green
	styleRed = lipgloss.NewStyle().
			Foreground(lipgloss.Color("196"))
	// Red
	styleYellow = lipgloss.NewStyle().
			Foreground(lipgloss.Color("220"))
		// Yellow

	styleName = lipgloss.NewStyle().
			Width(widthName).
			Foreground(lipgloss.Color("252"))
	// White
	styleAccount = lipgloss.NewStyle().
			Width(widthAccount).
			Foreground(lipgloss.Color("241"))
	// Gray
	styleBar = lipgloss.NewStyle().
			Width(widthBar).
			Foreground(lipgloss.Color("42"))
	// Green
	styleTimer = lipgloss.NewStyle().
			Width(widthTimer).
			Align(lipgloss.Right).
			Foreground(lipgloss.Color("241"))
		// Gray

	// Separator (optional visual spacer)
	sep = lipgloss.NewStyle().Foreground(lipgloss.Color("236")).SetString(" : ")
)

// --- Model ---
type item struct {
	vault.Item
	currentCode string
	remaining   int
	percent     float64
}

func (i item) Title() string {
	return renderRow(i.Issuer, i.currentCode, 30, 30)
	// return fmt.Sprintf("%s:%s -> %s", i.Issuer, i.Account, i.currentCode)
}

func (i item) Description() string { return i.Account }

func (i item) FilterValue() string {
	return fmt.Sprintf("%s:%s -> %s", i.Issuer, i.Account, i.currentCode)
}

type model struct {
	items      []item
	filtered   []item
	cursor     int
	filterMode bool
	filter     textinput.Model
	copyMsg    string
	copyTimer  int
	tableRows  []table.Row
}

type authList struct {
	items []item
	list  list.Model
}

// TickMsg is sent every second to update timers
type TickMsg time.Time

func doTick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return TickMsg(t)
	})
}

func tuiAction(ctx context.Context, cmd *cli.Command) error {
	cfg := config.Get()
	key, err := vault.GetMasterKey()
	if err != nil {
		return err
	}

	v, err := vault.Load(cfg.Paths.Vault, key)
	if err != nil {
		return err
	}

	var l authList

	var items []item
	for _, i := range v.Items {
		items = append(items, item{Item: i})
	}

	sort.Slice(
		items,
		func(i, j int) bool { return items[i].Issuer < items[j].Issuer },
	)

	l.items = items

	var items2 []list.Item

	for _, i := range l.items {
		items2 = append(items2, i)
	}

	delegate := list.NewDefaultDelegate()
	// delegate.ShowDescription = false

	l.list = list.New(items2, delegate, 0, 0)
	l.list.Title = "FOB 2FA"

	p := tea.NewProgram(l, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		return err
	}
	return nil
}

func (l authList) Init() tea.Cmd {
	l.generateCode()
	return doTick()
}

func (l authList) generateCode() {
	for i := range l.items {
		// Recalculate OTP
		it := &l.items[i]
		if it.Type == config.TypeTOTP {
			code, _ := otp.GenerateTOTP(it.Secret, it.Period, it.Digits)
			it.currentCode = code
			fmt.Println(it.currentCode)

			// Calc Time Remaining
			now := time.Now().Unix()
			it.remaining = it.Period - int(now%int64(it.Period))
			it.percent = float64(it.remaining) / float64(it.Period)
		}
	}
}

func (l authList) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case TickMsg:
		l.generateCode()

	case tea.WindowSizeMsg:
		h, v := docStyle.GetFrameSize()
		l.list.SetSize(msg.Width-h, msg.Height-v)

		// Clear "Copied" message after 2 ticks
		// if m.copyTimer > 0 {
		// 	m.copyTimer--
		// 	if m.copyTimer == 0 {
		// 		m.copyMsg = ""
		// 	}
		// }
		return l, doTick()

	// B. Key Presses
	case tea.KeyMsg:
		// 1. Filter Mode Input
		// if m.filterMode {
		// 	if msg.Type == tea.KeyEnter || msg.Type == tea.KeyEsc {
		// 		m.filterMode = false
		// 		m.filter.Blur()
		// 		return m, nil
		// 	}
		// 	m.filter, cmd = m.filter.Update(msg)
		// 	m.applyFilter()
		// 	return m, cmd
		// }

		// 2. Navigation Mode
		switch msg.String() {
		case "q", "ctrl+c":
			return l, tea.Quit

			// case "up", "k":
			// 	if m.cursor > 0 {
			// 		m.cursor--
			// 	}
			//
			// case "down", "j":
			// 	if m.cursor < len(m.filtered)-1 {
			// 		m.cursor++
			// 	}
			//
			// case "/":
			// 	m.filterMode = true
			// 	m.filter.Focus()
			// 	return m, nil
			//
			// case "enter", " ":
			// 	if len(m.filtered) > 0 {
			// 		selected := m.filtered[m.cursor]
			// 		// Copy raw code (remove spaces)
			// 		// cleanCode := strings.ReplaceAll(selected.currentCode, " ", "")
			// 		// CopyToClipboard(cleanCode)
			// 		m.copyMsg = fmt.Sprintf("Copied %s!", selected.Name)
			// 		m.copyTimer = 2 // Show for 2 seconds
			// 	}
		}
	}

	l.list, cmd = l.list.Update(msg)

	return l, cmd
}

func (l authList) View() string {
	return docStyle.Render(l.list.View())
}

// Helper to prevent misalignment
func truncate(s string, max int) string {
	if len(s) > max {
		return s[:max-1] + "…"
	}
	return s
}

// renderRow renders a single aligned row
func renderRow(name, code string, remaining, period int) string {
	// 1. Truncate text if it's too long to prevent alignment breaking
	name = truncate(name, widthName)

	// 2. Generate Progress Bar
	// Example: ■■■■■------
	// percent := float64(remaining) / float64(period)
	// filledCount := int(float64(widthBar-1) * percent) // -1 for safety
	// bar := strings.Repeat(
	// 	"■",
	// 	filledCount,
	// ) + strings.Repeat(
	// 	"-",
	// 	(widthBar-1)-filledCount,
	// )

	// 3. Render Columns
	return lipgloss.JoinHorizontal(lipgloss.Left,
		styleName.Render(name),
		styleCode.Render(code),
		// styleBar.Render(bar),
	)
}
