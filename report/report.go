package report

import (
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/pterm/pterm"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
)

type MatchOutput struct {
	Label     string
	Code      string
	Remaining int
}

type style struct {
	success lipgloss.Style
	error   lipgloss.Style
}

var (
	styleSuccess = lipgloss.NewStyle().
			Foreground(lipgloss.Color("42")).
			Bold(true)
	styleSubtle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241"))
	styleCode = lipgloss.NewStyle().
			Foreground(lipgloss.Color("212")).
			Bold(true)
)

var defaultStyle = style{
	success: lipgloss.NewStyle().
		Foreground(lipgloss.Color("#78BC61")),
	error: lipgloss.NewStyle().
		Foreground(lipgloss.Color("#DA3E52")),
}

func reportWriter(w io.Writer) *colorprofile.Writer {
	// NO_COLOR should also suppress bold and reset sequences.
	if os.Getenv("NO_COLOR") != "" {
		return &colorprofile.Writer{Forward: w, Profile: colorprofile.NoTTY}
	}

	return colorprofile.NewWriter(w, os.Environ())
}

// PrintSuccess displays the confirmation and the immediate TOTP code.
func PrintSuccess(w io.Writer, item *vault.Item, code string) {
	w = reportWriter(w)
	check := styleSuccess.Render("✓ Added")
	name := styleSuccess.Render(item.Issuer)

	if item.Account != "" {
		account := styleSubtle.Render(fmt.Sprintf("(%s)", item.Account))
		fmt.Fprintf(w, "%s %s %s\n", check, name, account)
	} else {
		fmt.Fprintf(w, "%s %s\n", check, name)
	}

	if code != "" {
		fmt.Fprintf(w, "  %s\n", styleCode.Render(otp.FormatCode(code)))
	}
}

// PrintCopied displays a clipboard copy confirmation.
func PrintCopied(w io.Writer, label string) {
	check := styleSuccess.Render("✓ Copied")
	fmt.Fprintf(reportWriter(w), "%s %s code to clipboard\n", check, label)
}

// PrintRemoved displays a deletion confirmation.
func PrintRemoved(w io.Writer, label string) {
	check := styleSuccess.Render("✓ Removed")
	fmt.Fprintf(reportWriter(w), "%s %s\n", check, label)
}

// PrintRenamed displays a rename confirmation.
func PrintRenamed(w io.Writer, oldLabel, newLabel string) {
	check := styleSuccess.Render("✓ Renamed")
	fmt.Fprintf(reportWriter(w), "%s %s → %s\n", check, oldLabel, newLabel)
}

// PrintPasswordChanged displays a vault password change confirmation.
func PrintPasswordChanged(w io.Writer, vaultName string) {
	check := styleSuccess.Render("✓ Updated")
	fmt.Fprintf(
		reportWriter(w),
		"%s password for vault %s (older backups still use the previous password)\n",
		check,
		vaultName,
	)
}

// PrintMatches renders a table of matching items with their codes and remaining time.
func PrintMatches(w io.Writer, matches []MatchOutput) {
	nameStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	codeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("212")).Bold(true)
	timerStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("241"))

	const columnPadding = 4

	tw := tabwriter.NewWriter(reportWriter(w), 0, 0, columnPadding, ' ', 0)
	for _, m := range matches {
		fmt.Fprintf(
			tw,
			"%s\t%s\t%s\n",
			nameStyle.Render(m.Label),
			codeStyle.Render(otp.FormatCode(m.Code)),
			timerStyle.Render(fmt.Sprintf("%ds", m.Remaining)),
		)
	}

	_ = tw.Flush()
}

// PrintList writes each stored account label on its own line.
func PrintList(w io.Writer, items []vault.Item) {
	for i := range items {
		fmt.Fprintln(w, items[i].Label())
	}
}

// Fatal prints an error to stderr and exits with a non-zero status code.
func Fatal(err error) {
	fmt.Fprintln(reportWriter(os.Stderr), defaultStyle.error.Render(err.Error()))
	os.Exit(apperr.ExitCodeOf(err))
}

func ShortHelp(helpText string) {
	pterm.Fprintln(config.Stderr, helpText)
}
