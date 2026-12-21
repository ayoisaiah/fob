package app

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"golang.org/x/term"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
)

type matchOutput struct {
	Issuer    string `json:"issuer"`
	Account   string `json:"account,omitempty"`
	Type      string `json:"type,omitempty"`
	Code      string `json:"code"`
	Label     string `json:"-"`
	Period    int    `json:"period,omitzero"`
	Remaining int    `json:"remaining,omitzero"`
	Counter   uint64 `json:"counter,omitzero"`
}

func reportTheme() theme {
	isDark := true
	if term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) {
		isDark = lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
	}

	return newTheme(isDark)
}

func reportWriter(w io.Writer) *colorprofile.Writer {
	// NO_COLOR should also suppress bold and reset sequences.
	if os.Getenv("NO_COLOR") != "" {
		return &colorprofile.Writer{Forward: w, Profile: colorprofile.NoTTY}
	}

	return colorprofile.NewWriter(w, os.Environ())
}

// PrintSuccess displays the confirmation and the immediate TOTP code.
func printSuccess(w io.Writer, item *account.Entry, code string) {
	t := reportTheme()
	styleSuccess := lipgloss.NewStyle().Foreground(t.code).Bold(true)
	styleCode := lipgloss.NewStyle().Foreground(t.accentColor).Bold(true)

	w = reportWriter(w)
	check := styleSuccess.Render("✓ Added")
	name := styleSuccess.Render(item.Issuer)

	if item.Account != "" {
		acct := t.dim.Render(fmt.Sprintf("(%s)", item.Account))
		fmt.Fprintf(w, "%s %s %s\n", check, name, acct)
	} else {
		fmt.Fprintf(w, "%s %s\n", check, name)
	}

	if code != "" {
		fmt.Fprintf(w, "  %s\n", styleCode.Render(otp.FormatCode(code)))
	}
}

// PrintCopied displays a clipboard copy confirmation.
func printCopied(w io.Writer, label string) {
	t := reportTheme()
	check := lipgloss.NewStyle().Foreground(t.code).Bold(true).Render("✓ Copied")
	fmt.Fprintf(reportWriter(w), "%s %s code to clipboard\n", check, label)
}

// PrintRemoved displays a deletion confirmation.
func printRemoved(w io.Writer, label string) {
	t := reportTheme()
	check := lipgloss.NewStyle().Foreground(t.code).Bold(true).Render("✓ Removed")
	fmt.Fprintf(reportWriter(w), "%s %s\n", check, label)
}

// PrintRenamed displays a rename confirmation.
func printRenamed(w io.Writer, oldLabel, newLabel string) {
	t := reportTheme()
	check := lipgloss.NewStyle().Foreground(t.code).Bold(true).Render("✓ Renamed")
	fmt.Fprintf(reportWriter(w), "%s %s → %s\n", check, oldLabel, newLabel)
}

// printMoved displays a cross-vault move confirmation.
func printMoved(w io.Writer, label, srcVault, dstVault string) {
	t := reportTheme()
	check := lipgloss.NewStyle().Foreground(t.code).Bold(true).Render("✓ Moved")
	fmt.Fprintf(reportWriter(w), "%s %s (%s → %s)\n", check, label, srcVault, dstVault)
}

func printImportDiff(w io.Writer, diff *vault.ImportDiff, skipped int) {
	t := reportTheme()
	out := reportWriter(w)

	const columnPadding = 4

	maxLabel := 0
	for i := range diff.Entries {
		maxLabel = max(maxLabel, lipgloss.Width(diff.Entries[i].Label))
	}

	for i := range diff.Entries {
		e := &diff.Entries[i]

		var glyph, reason string

		switch e.Status {
		case vault.ImportStatusNew:
			glyph = lipgloss.NewStyle().Foreground(t.code).Bold(true).Render("✓")
			reason = t.body.Render(e.Reason)
		case vault.ImportStatusDuplicate:
			glyph = t.dim.Render("=")
			reason = t.dim.Render(e.Reason)
		case vault.ImportStatusConflict:
			glyph = lipgloss.NewStyle().Foreground(t.urgent).Bold(true).Render("!")
			reason = lipgloss.NewStyle().Foreground(t.urgent).Render(e.Reason)
		}

		pad := strings.Repeat(" ", maxLabel-lipgloss.Width(e.Label)+columnPadding)
		fmt.Fprintf(out, "  %s %s%s%s\n", glyph, e.Label, pad, reason)
	}

	summary := fmt.Sprintf(
		"%d new · %d duplicate · %d conflict",
		diff.New,
		diff.Duplicates,
		diff.Conflicts,
	)
	if skipped > 0 {
		summary += fmt.Sprintf(" · %d skipped", skipped)
	}

	fmt.Fprintf(out, "\n  %s\n", summary)
}

// PrintPasswordChanged displays a vault password change confirmation.
func printPasswordChanged(w io.Writer, vaultName string) {
	t := reportTheme()
	check := lipgloss.NewStyle().Foreground(t.code).Bold(true).Render("✓ Updated")
	fmt.Fprintf(
		reportWriter(w),
		"%s password for vault %s\n",
		check,
		vaultName,
	)
}

// PrintMatches renders a table of matching items with their codes and remaining time.
func printMatches(w io.Writer, matches []matchOutput) {
	t := reportTheme()
	nameStyle := t.body
	codeStyle := lipgloss.NewStyle().Foreground(t.accentColor).Bold(true)
	timerStyle := t.dim

	const columnPadding = 4

	tw := tabwriter.NewWriter(reportWriter(w), 0, 0, columnPadding, ' ', 0)

	for _, m := range matches {
		meta := fmt.Sprintf("%ds", m.Remaining)
		if m.Type == string(account.TypeHOTP) {
			meta = fmt.Sprintf("#%d", m.Counter)
		}

		fmt.Fprintf(
			tw,
			"%s\t%s\t%s\n",
			nameStyle.Render(m.Label),
			codeStyle.Render(otp.FormatCode(m.Code)),
			timerStyle.Render(meta),
		)
	}

	_ = tw.Flush()
}

// PrintList writes each stored account label on its own line.
func printList(w io.Writer, items []account.Entry) {
	for i := range items {
		fmt.Fprintln(w, items[i].Label())
	}
}

type listEntryJSON struct {
	Label     string `json:"label"`
	Issuer    string `json:"issuer"`
	Account   string `json:"account,omitempty"`
	Type      string `json:"type,omitempty"`
	Algorithm string `json:"algorithm"`
	Digits    int    `json:"digits"`
	Period    int    `json:"period,omitzero"`
	Counter   uint64 `json:"counter,omitzero"`
	Pinned    bool   `json:"pinned,omitzero"`
}

func printListJSON(w io.Writer, items []account.Entry) error {
	out := make([]listEntryJSON, len(items))
	for i := range items {
		item := &items[i]
		out[i] = listEntryJSON{
			Label:     item.Label(),
			Issuer:    item.Issuer,
			Account:   item.Account,
			Type:      string(item.EffectiveType()),
			Algorithm: string(item.Algorithm),
			Digits:    item.Digits,
			Period:    item.Period,
			Counter:   item.Counter,
			Pinned:    item.IsPinned(),
		}
	}

	return writeJSON(w, out)
}

type importDryRunJSON struct {
	Validated  int `json:"validated"`
	Duplicates int `json:"duplicates"`
	Skipped    int `json:"skipped"`
}

type importDiffEntryJSON struct {
	Label  string `json:"label"`
	Status string `json:"status"`
	Reason string `json:"reason"`
}

type importCompareJSON struct {
	Entries    []importDiffEntryJSON `json:"entries"`
	New        int                   `json:"new"`
	Duplicates int                   `json:"duplicates"`
	Conflicts  int                   `json:"conflicts"`
	Skipped    int                   `json:"skipped"`
}

type keychainStatusJSON struct {
	Vault   string `json:"vault"`
	Enabled bool   `json:"enabled"`
}

func printImportDiffJSON(w io.Writer, diff *vault.ImportDiff, skipped int) error {
	entries := make([]importDiffEntryJSON, len(diff.Entries))
	for i := range diff.Entries {
		e := &diff.Entries[i]

		var status string

		switch e.Status {
		case vault.ImportStatusNew:
			status = "new"
		case vault.ImportStatusDuplicate:
			status = "duplicate"
		case vault.ImportStatusConflict:
			status = "conflict"
		}

		entries[i] = importDiffEntryJSON{
			Label:  e.Label,
			Status: status,
			Reason: e.Reason,
		}
	}

	return writeJSON(w, importCompareJSON{
		New:        diff.New,
		Duplicates: diff.Duplicates,
		Conflicts:  diff.Conflicts,
		Skipped:    skipped,
		Entries:    entries,
	})
}

func writeJSON(w io.Writer, v any) error {
	if err := json.MarshalWrite(w, v, jsontext.WithIndent("  ")); err != nil {
		return err
	}

	_, err := io.WriteString(w, "\n")

	return err
}

// exitCodeOf maps err to the documented CLI exit code table.
func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}

	if errors.Is(err, context.Canceled) {
		return exitInterrupted
	}

	if errors.Is(err, huh.ErrUserAborted) {
		return exitCancelled
	}

	if code := apperr.ExitCodeOf(err); code != 1 {
		return code
	}

	switch {
	case errors.Is(err, vault.ErrUnlockFailed), errors.Is(err, vault.ErrKeychainUnavailable):
		return exitUnlockFailed
	case errors.Is(err, vault.ErrNoTTY):
		return exitUsage
	case errors.Is(err, vault.ErrVaultBusy), errors.Is(err, vault.ErrVaultChanged):
		return exitVaultBusy
	default:
		return 1
	}
}

// Fatal prints an error to stderr and exits with a non-zero status code.
func Fatal(err error) {
	t := reportTheme()
	errStyle := lipgloss.NewStyle().Foreground(t.urgent)
	fmt.Fprintln(reportWriter(os.Stderr), errStyle.Render(err.Error()))
	os.Exit(exitCodeOf(err))
}
