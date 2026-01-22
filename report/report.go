// Package report provides details about the renaming operation in table or json
// format
package report

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
	"github.com/charmbracelet/lipgloss"
	"github.com/pterm/pterm"
)

type style struct {
	success lipgloss.Style
	error   lipgloss.Style
}

var (
	styleSuccess = lipgloss.NewStyle().
			Foreground(lipgloss.Color("42")).
			Bold(true)
	// Green
	styleSubtle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))
	// Gray
	styleCode = lipgloss.NewStyle().
			Foreground(lipgloss.Color("212")).
			Bold(true)
	// Pink/Magenta
)

var defaultStyle = style{
	success: lipgloss.NewStyle().
		Foreground(lipgloss.Color("#78BC61")),
	error: lipgloss.NewStyle().
		Foreground(lipgloss.Color("#DA3E52")),
}

// PrintSuccess displays the confirmation and the immediate TOTP code.
func PrintSuccess(item vault.Item) {
	// 1. The "Added" Message
	// Output: "✓ Added github (john@example.com)"
	check := styleSuccess.Render("✓ Added")
	name := styleSuccess.Render(item.Issuer)
	account := styleSubtle.Render(fmt.Sprintf("(%s)", item.Account))

	fmt.Printf("%s %s %s\n", check, name, account)

	// // 2. The Immediate Code (Delight Factor)
	// // Don't force them to run a new command; show the code they need right now.
	// if item.Type == vault.TypeTOTP || item.Type == vault.TypeSteam {
	// 	code, err := otp.GenerateCode(
	// 		item.Type,
	// 		item.Secret,
	// 		item.Period,
	// 		item.Digits,
	// 		item.Counter,
	// 		item.Algorithm.HashFunc(),
	// 	)
	// 	if err == nil {
	// 		// Format the code nicely (e.g. "123 456")
	// 		formatted := formatCode(code)
	// 		fmt.Printf("  %s\n", styleCode.Render(formatted))
	//
	// 		// Optional: Show expiry
	// 		// remaining := item.Period - (time.Now().Unix() % item.Period)
	// 		// fmt.Printf("  %s\n", styleSubtle.Render(fmt.Sprintf("%ds remaining", remaining)))
	// 	}
	// }
}

// Helper to split code into groups (e.g. 123456 -> 123 456)
func formatCode(code string) string {
	if len(code) == 6 {
		return code[:3] + " " + code[3:]
	}
	return code
}

func Fatal(err error) {
	fmt.Println(defaultStyle.error.Render(err.Error()))
	os.Exit(1)
}

func ShortHelp(helpText string) {
	pterm.Fprintln(config.Stderr, helpText)
}

// PrintMatches renders a list of items with their current codes.
func PrintMatches(label string, code string) {
	// Styles
	nameStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("252"))
		// White
	codeStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("212")).
		Bold(true)
		// Pink

	// Tabwriter for alignment
	// minwidth, tabwidth, padding, padchar, flags
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 4, ' ', 0)

	row := fmt.Sprintf("  %s\t%s",
		nameStyle.Render(label),
		codeStyle.Render(code),
	)

	fmt.Fprintln(w, row)

	w.Flush()
	fmt.Println() // Trailing newline
}
