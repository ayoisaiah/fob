package report_test

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/report"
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
			report.PrintSuccess(&out, &vault.Item{Issuer: "Work", Account: "me"}, "123456")
			report.PrintCopied(&out, "Work")
			report.PrintRemoved(&out, "Work")
			report.PrintMatches(
				&out,
				[]report.MatchOutput{{Label: "Work", Code: "123456", Remaining: 10}},
			)

			const want = "✓ Added Work (me)\n  123 456\n✓ Copied Work code to clipboard\n✓ Removed Work\nWork    123 456    10s\n"
			if out.String() != want {
				t.Errorf("unexpected report output %q", out.String())
			}
		})
	}
}

func TestFatalRedirected(t *testing.T) {
	if os.Getenv("FOB_TEST_FATAL") == "1" {
		report.Fatal(errors.New("test error"))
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
		base := &apperr.Error{Message: "missing %s", ExitCode: 2}
		report.Fatal(base.Fmt("github"))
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
