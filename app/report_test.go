//nolint:testpackage // Test unexported CLI report formatting helpers directly.
package app

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/vault"
)

func TestPlainReports(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("CLICOLOR_FORCE", "")

	for _, tc := range []struct{ name, tty, noColor string }{
		{"redirected", "0", ""},
		{"no color terminal", "1", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TTY_FORCE", tc.tty)
			t.Setenv("NO_COLOR", tc.noColor)

			var out strings.Builder

			cmd := &cli.Command{Writer: &out, ErrWriter: &out}
			entry := &account.Entry{Issuer: "Work", Account: "me"}
			printSuccess(cmd, entry, false)
			printSuccess(cmd, entry, true)
			printCopied(cmd, "Work")
			printRemoved(cmd, "Work")
			printMatches(
				cmd,
				[]matchOutput{
					{Label: "Work", Code: "123456", Remaining: 10},
					{Label: "Next", Code: "654321", StartsIn: 10, Remaining: 40},
				},
			)

			const want = "✓ Added Work:me\n✓ Added Work:me — code copied to clipboard\n✓ Copied Work code to clipboard\n✓ Removed Work\nWork    123 456    10s\nNext    654 321    in 10s\n"
			if out.String() != want {
				t.Errorf("unexpected report output %q", out.String())
			}
		})
	}
}

func TestFatalRedirected(t *testing.T) {
	if os.Getenv("FOB_TEST_FATAL") == "1" {
		Fatal(errors.New("test error"))
	}

	t.Setenv("FOB_TEST_FATAL", "1")
	t.Setenv("TTY_FORCE", "0")
	t.Setenv("CLICOLOR_FORCE", "")
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestFatalRedirected$")
	_, err := cmd.Output()

	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		t.Fatalf("expected exit error, got %v", err)
	}

	if exit.ExitCode() != 1 || string(exit.Stderr) != "test error\n" {
		t.Fatalf("unexpected fatal result %v, stderr %q", err, exit.Stderr)
	}
}

func TestFatalExitCode(t *testing.T) {
	if os.Getenv("FOB_TEST_FATAL_CODE") == "1" {
		Fatal((&apperr.Error{Message: "missing github", ExitCode: 2}))
	}

	t.Setenv("FOB_TEST_FATAL_CODE", "1")
	t.Setenv("TTY_FORCE", "0")
	t.Setenv("CLICOLOR_FORCE", "")
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestFatalExitCode$")
	_, err := cmd.Output()

	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		t.Fatalf("expected exit error, got %v", err)
	}

	if exit.ExitCode() != 2 || string(exit.Stderr) != "missing github\n" {
		t.Fatalf("unexpected fatal result %v, stderr %q", err, exit.Stderr)
	}
}

const testRenameReason = "same name, different secret"

func TestPrintImportDiff(t *testing.T) {
	t.Setenv("TTY_FORCE", "0")
	t.Setenv("CLICOLOR_FORCE", "")

	var out strings.Builder

	diff := vault.ImportDiff{
		New:        2,
		Duplicates: 1,
		Renamed: []vault.RenamedEntry{
			{From: "AWS:production", To: "AWS:production (2)", Reason: testRenameReason},
		},
		Entries: []vault.ImportDiffEntry{
			{Label: "GitHub:personal", Reason: "New", Status: vault.ImportStatusNew},
			{Label: "GitLab:work", Reason: "New", Status: vault.ImportStatusNew},
			{
				Label:  "Google:personal",
				Reason: "Already exists",
				Status: vault.ImportStatusDuplicate,
			},
			{
				Label:    "AWS:production",
				NewLabel: "AWS:production (2)",
				Reason:   testRenameReason,
				Status:   vault.ImportStatusRenamed,
			},
		},
	}

	printImportDiff(&cli.Command{ErrWriter: &out}, &diff, nil)

	const want = "  ✓ GitHub:personal                        New\n" +
		"  ✓ GitLab:work                            New\n" +
		"  = Google:personal                        Already exists\n" +
		"  ~ AWS:production → AWS:production (2)    same name, different secret\n" +
		"\n  2 new · 1 duplicate · 1 renamed\n"

	if out.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestPrintImportSummary(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	printImportSummary(
		&out,
		"Imported",
		18,
		1,
		[]vault.RenamedEntry{
			{From: "GitHub:ayo", To: "GitHub:ayo (2)", Reason: testRenameReason},
		},
		[]vault.SkippedEntry{
			{Name: "Old VPN", Reason: "invalid secret"},
		},
	)

	const want = "Imported 18 accounts. 1 was already in your vault.\n" +
		"Renamed 1:\n" +
		"  GitHub:ayo → GitHub:ayo (2)   same name, different secret\n" +
		"Left out 1:\n" +
		"  Old VPN                       invalid secret\n"

	if out.String() != want {
		t.Fatalf("got:\n%q\nwant:\n%q", out.String(), want)
	}

	out.Reset()
	printImportSummary(&out, "Validated", 1, 2, nil, nil)

	const wantDryRun = "Validated 1 account. 2 were repeated in the file.\n"
	if out.String() != wantDryRun {
		t.Fatalf("dry run got:\n%q\nwant:\n%q", out.String(), wantDryRun)
	}
}
