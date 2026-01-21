package app

import (
	"context"
	"sort"
	"time"

	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/urfave/cli/v3"
)

// --- Styles ---
var (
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
)

// --- Model ---
type item struct {
	vault.Item
	currentCode string
	remaining   int
	percent     float64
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

type list struct {
	items   []item
	rows    []table.Row
	columns []table.Column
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

	// var m model

	var l list

	// 2. Prepare Items
	var items []item
	for _, i := range v.Items {
		items = append(items, item{Item: i})
	}
	// Sort alphabetically
	sort.Slice(
		items,
		func(i, j int) bool { return items[i].Issuer < items[j].Issuer },
	)

	l.items = items

	// // 3. Setup Filter Input
	// ti := textinput.New()
	// ti.Placeholder = "Filter..."
	// ti.CharLimit = 20
	// ti.Width = 20

	// m.items = items
	// m.filtered = items
	// m.filter = ti

	// 4. Run Program
	p := tea.NewProgram(l)
	if _, err := p.Run(); err != nil {
		return err
	}
	return nil
}

func (l list) Init() tea.Cmd {
	return doTick()
}

func (l list) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// var cmd tea.Cmd

	switch msg := msg.(type) {
	case TickMsg:
		for i := range l.items {
			// Recalculate OTP
			it := &l.items[i]
			if it.Type == config.TypeTOTP {
				code, _ := otp.GenerateTOTP(it.Secret, it.Period, it.Digits)
				it.currentCode = code

				// Calc Time Remaining
				now := time.Now().Unix()
				it.remaining = it.Period - int(now%int64(it.Period))
				it.percent = float64(it.remaining) / float64(it.Period)
			}
		}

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

	return l, nil
}

// // --- Helper: Filter Logic ---
// func (m *model) applyFilter() {
// 	query := strings.ToLower(m.filter.Value())
// 	var matches []item
// 	for _, i := range m.items {
// 		if strings.Contains(strings.ToLower(i.Name), query) ||
// 			strings.Contains(strings.ToLower(i.Account), query) {
// 			matches = append(matches, i)
// 		}
// 	}
// 	m.filtered = matches
// 	m.cursor = 0 // Reset cursor
// }

func (l list) View() string {
	// s := "\n"
	l.columns = []table.Column{
		{Title: "Name", Width: 4},
		{Title: "Account", Width: 20},
		{Title: "Code", Width: 8},
		// {Title: "Population", Width: 10},
	}

	for _, v := range l.items {
		l.rows = append(l.rows, table.Row{
			v.Issuer, v.Account, v.currentCode,
		})
	}

	// Header / Filter Bar
	// if m.filterMode || m.filter.Value() != "" {
	// 	s += fmt.Sprintf("Search: %s\n\n", m.filter.View())
	// }

	// Status Message (Copied!)
	// if m.copyMsg != "" {
	// 	s += lipgloss.NewStyle().
	// 		Background(lipgloss.Color("42")).
	// 		Foreground(lipgloss.Color("0")).
	// 		Padding(0, 1).
	// 		Render(m.copyMsg) +
	// 		"\n\n"
	// }

	t := table.New(
		table.WithColumns(l.columns),
		table.WithRows(l.rows),
		table.WithFocused(true),
		// table.WithHeight(7),
	)

	return t.View()
}

// Helper to prevent misalignment
func truncate(s string, max int) string {
	if len(s) > max {
		return s[:max-1] + "…"
	}
	return s
}
