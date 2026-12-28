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
	"sync"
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
	StartsIn  int    `json:"starts_in,omitzero"`
	Counter   uint64 `json:"counter,omitzero"`
}

var detectDarkBackground = sync.OnceValue(func() bool {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		return true
	}

	return lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
})

func reportTheme() theme {
	return newTheme(detectDarkBackground())
}

func reportWriter(w io.Writer) *colorprofile.Writer {
	// NO_COLOR should also suppress bold and reset sequences.
	if os.Getenv("NO_COLOR") != "" {
		return &colorprofile.Writer{Forward: w, Profile: colorprofile.NoTTY}
	}

	return colorprofile.NewWriter(w, os.Environ())
}

func printConfigWarning(w io.Writer, err error) {
	fmt.Fprintf(reportWriter(w), "warning: %v. Using default settings.\n", err)
}

// printSuccess displays the enrollment confirmation.
func printSuccess(w io.Writer, item *account.Entry, copied bool) {
	t := reportTheme()
	styleSuccess := lipgloss.NewStyle().Foreground(t.code).Bold(true)

	w = reportWriter(w)
	check := styleSuccess.Render("✓ Added")

	name := styleSuccess.Render(item.Label())
	if copied {
		name += " " + t.dim.Render("— code copied to clipboard")
	}

	fmt.Fprintf(w, "%s %s\n", check, name)
}

func printCode(w io.Writer, code string) error {
	if f, ok := w.(*os.File); ok && isTerminal(f) {
		style := lipgloss.NewStyle().Foreground(reportTheme().accentColor).Bold(true)
		code = style.Render(otp.FormatCode(code))
		w = reportWriter(w)
	}

	if _, err := fmt.Fprintln(w, code); err != nil {
		return fmt.Errorf("write code: %w", err)
	}

	return nil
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

const maxDisplayLabelLen = 48

func truncateLabel(s string) string {
	r := []rune(s)
	if len(r) <= maxDisplayLabelLen {
		return s
	}

	return string(r[:maxDisplayLabelLen-1]) + "…"
}

func pluralAccount(n int) string {
	if n == 1 {
		return "account"
	}

	return "accounts"
}

func printImportSummary(
	w io.Writer,
	verb string,
	count, duplicates int,
	renamed []vault.RenamedEntry,
	leftOut []vault.SkippedEntry,
) {
	dupReason := "already in your vault"
	if verb == "Validated" {
		dupReason = "repeated in the file"
	}

	switch {
	case duplicates == 1:
		fmt.Fprintf(
			w,
			"%s %d %s. 1 was %s.\n",
			verb,
			count,
			pluralAccount(count),
			dupReason,
		)
	case duplicates > 1:
		fmt.Fprintf(
			w,
			"%s %d %s. %d were %s.\n",
			verb,
			count,
			pluralAccount(count),
			duplicates,
			dupReason,
		)
	default:
		fmt.Fprintf(w, "%s %d %s.\n", verb, count, pluralAccount(count))
	}

	const columnPadding = 3

	maxName := 0

	for i := range renamed {
		pair := truncateLabel(renamed[i].From) + " → " + truncateLabel(renamed[i].To)
		maxName = max(maxName, lipgloss.Width(pair))
	}

	for i := range leftOut {
		maxName = max(maxName, lipgloss.Width(truncateLabel(leftOut[i].Name)))
	}

	if len(renamed) > 0 {
		fmt.Fprintf(w, "Renamed %d:\n", len(renamed))

		for i := range renamed {
			pair := truncateLabel(renamed[i].From) + " → " + truncateLabel(renamed[i].To)
			pad := strings.Repeat(" ", maxName-lipgloss.Width(pair)+columnPadding)
			fmt.Fprintf(w, "  %s%s%s\n", pair, pad, renamed[i].Reason)
		}
	}

	if len(leftOut) > 0 {
		fmt.Fprintf(w, "Left out %d:\n", len(leftOut))

		for i := range leftOut {
			name := truncateLabel(leftOut[i].Name)
			pad := strings.Repeat(" ", maxName-lipgloss.Width(name)+columnPadding)
			fmt.Fprintf(w, "  %s%s%s\n", name, pad, leftOut[i].Reason)
		}
	}
}

func printImportDiff(w io.Writer, diff *vault.ImportDiff, leftOut []vault.SkippedEntry) {
	t := reportTheme()
	out := reportWriter(w)

	const columnPadding = 4

	maxLabel := 0

	for i := range diff.Entries {
		display := truncateLabel(diff.Entries[i].Label)
		if diff.Entries[i].Status == vault.ImportStatusRenamed {
			display += " → " + truncateLabel(diff.Entries[i].NewLabel)
		}

		maxLabel = max(maxLabel, lipgloss.Width(display))
	}

	for i := range leftOut {
		maxLabel = max(maxLabel, lipgloss.Width(truncateLabel(leftOut[i].Name)))
	}

	for i := range diff.Entries {
		e := &diff.Entries[i]
		display := truncateLabel(e.Label)

		var glyph, reason string

		switch e.Status {
		case vault.ImportStatusNew:
			glyph = lipgloss.NewStyle().Foreground(t.code).Bold(true).Render("✓")
			reason = t.body.Render(e.Reason)
		case vault.ImportStatusDuplicate:
			glyph = t.dim.Render("=")
			reason = t.dim.Render(e.Reason)
		case vault.ImportStatusRenamed:
			display += " → " + truncateLabel(e.NewLabel)
			glyph = lipgloss.NewStyle().Foreground(t.urgent).Bold(true).Render("~")
			reason = lipgloss.NewStyle().Foreground(t.urgent).Render(e.Reason)
		}

		pad := strings.Repeat(" ", maxLabel-lipgloss.Width(display)+columnPadding)
		fmt.Fprintf(out, "  %s %s%s%s\n", glyph, display, pad, reason)
	}

	for i := range leftOut {
		name := truncateLabel(leftOut[i].Name)
		glyph := lipgloss.NewStyle().Foreground(t.urgent).Bold(true).Render("!")
		reason := lipgloss.NewStyle().Foreground(t.urgent).Render(leftOut[i].Reason)
		pad := strings.Repeat(" ", maxLabel-lipgloss.Width(name)+columnPadding)
		fmt.Fprintf(out, "  %s %s%s%s\n", glyph, name, pad, reason)
	}

	summary := fmt.Sprintf(
		"%d new · %d duplicate · %d renamed",
		diff.New,
		diff.Duplicates,
		len(diff.Renamed),
	)
	if len(leftOut) > 0 {
		summary += fmt.Sprintf(" · %d left out", len(leftOut))
	}

	fmt.Fprintf(out, "\n  %s\n", summary)
}

// printPasswordChanged displays a vault password change confirmation and keychain summary.
func printPasswordChanged(w io.Writer, vaultName string, res vault.PasswordChangeResult) {
	t := reportTheme()
	out := reportWriter(w)
	check := lipgloss.NewStyle().Foreground(t.code).Bold(true).Render("✓ Changed")
	fmt.Fprintf(out, "%s password for vault %s\n", check, vaultName)

	if res.KeychainKept {
		fmt.Fprintln(out, "Keychain unlock still works on this machine.")
	}

	if res.RemovedSlots > 0 {
		noun := "keychain unlocks"
		if res.RemovedSlots == 1 {
			noun = "keychain unlock"
		}

		if res.KeychainKept {
			fmt.Fprintf(
				out,
				"Removed %d other %s. To use one again, run\n`fob vault keychain enable` on that machine.\n",
				res.RemovedSlots,
				noun,
			)
		} else {
			fmt.Fprintf(
				out,
				"Removed %d %s. To use one again, run\n`fob vault keychain enable` on that machine.\n",
				res.RemovedSlots,
				noun,
			)
		}
	}

	if res.Warning != nil {
		fmt.Fprintf(out, "warning: %v\n", res.Warning)
	}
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
		if m.StartsIn > 0 {
			meta = fmt.Sprintf("in %ds", m.StartsIn)
		} else if m.Type == string(account.TypeHOTP) {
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
	Renamed    []vault.RenamedEntry `json:"renamed,omitempty"`
	LeftOut    []vault.SkippedEntry `json:"left_out,omitempty"`
	Validated  int                  `json:"validated"`
	Duplicates int                  `json:"duplicates"`
}

type importDiffEntryJSON struct {
	Label    string `json:"label"`
	NewLabel string `json:"new_label,omitempty"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
}

type importCompareJSON struct {
	Entries    []importDiffEntryJSON `json:"entries"`
	Renamed    []vault.RenamedEntry  `json:"renamed,omitempty"`
	LeftOut    []vault.SkippedEntry  `json:"left_out,omitempty"`
	New        int                   `json:"new"`
	Duplicates int                   `json:"duplicates"`
}

type keychainStatusJSON struct {
	Vault   string `json:"vault"`
	Enabled bool   `json:"enabled"`
}

func printImportDiffJSON(
	w io.Writer,
	diff *vault.ImportDiff,
	leftOut []vault.SkippedEntry,
) error {
	entries := make([]importDiffEntryJSON, len(diff.Entries))
	for i := range diff.Entries {
		e := &diff.Entries[i]

		var status string

		switch e.Status {
		case vault.ImportStatusNew:
			status = "new"
		case vault.ImportStatusDuplicate:
			status = "duplicate"
		case vault.ImportStatusRenamed:
			status = "renamed"
		}

		entries[i] = importDiffEntryJSON{
			Label:    e.Label,
			NewLabel: e.NewLabel,
			Status:   status,
			Reason:   e.Reason,
		}
	}

	return writeJSON(w, importCompareJSON{
		New:        diff.New,
		Duplicates: diff.Duplicates,
		Renamed:    diff.Renamed,
		LeftOut:    leftOut,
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
	case errors.Is(err, vault.ErrUnlockFailed),
		errors.Is(err, vault.ErrKeychainUnavailable),
		errors.Is(err, vault.ErrKeychainTimeout):
		return exitUnlockFailed
	case errors.Is(err, ErrNoTTY):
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
