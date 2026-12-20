//nolint:testpackage // Exercise unexported clock, sleep, and clipboard hooks.
package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/internal/account"

	"github.com/adrg/xdg"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/otp"
)

func TestWaitForMinValidity(t *testing.T) {
	origNow, origSleep := nowFunc, sleepFunc
	defer func() {
		nowFunc, sleepFunc = origNow, origSleep
	}()

	items := []account.Entry{
		{Issuer: testGitHubIssuer, Period: 30},
	}

	t.Run("no wait at exact boundary", func(t *testing.T) {
		slept := false
		sleepFunc = func(context.Context, time.Duration) error {
			slept = true
			return nil
		}

		now := time.Unix(20, 0) // 10s left

		got, err := waitForMinValidity(t.Context(), nil, items, now, 10*time.Second)
		if err != nil || slept || !got.Equal(now) {
			t.Fatalf("got=(%v, %v) slept=%v", got, err, slept)
		}
	})

	t.Run("waits exact remaining time", func(t *testing.T) {
		now := time.Unix(26, 0) // 4s left
		after := time.Unix(30, 0)

		var gotWait time.Duration

		sleepFunc = func(_ context.Context, d time.Duration) error {
			gotWait = d
			return nil
		}
		nowFunc = func() time.Time { return after }

		var errBuf bytes.Buffer

		got, err := waitForMinValidity(t.Context(), &errBuf, items, now, 5*time.Second)
		if err != nil || gotWait != 4*time.Second || !got.Equal(after) {
			t.Fatalf("got=(%v, %v) wait=%v", got, err, gotWait)
		}

		if !strings.Contains(errBuf.String(), "Waiting 4s") {
			t.Fatalf("expected wait message on stderr, got %q", errBuf.String())
		}
	})

	t.Run("waits longest across multiple items", func(t *testing.T) {
		multi := []account.Entry{
			{Issuer: "short", Period: 30}, // at t=26, 4s left (< 10s)
			{Issuer: "long", Period: 60},  // at t=52, wait t=52 -> 8s left (< 10s)
		}
		now := time.Unix(52, 0) // 30s period: 8s left; 60s period: 8s left

		var gotWait time.Duration

		sleepFunc = func(_ context.Context, d time.Duration) error {
			gotWait = d
			return nil
		}
		nowFunc = func() time.Time { return time.Unix(60, 0) }

		if _, err := waitForMinValidity(t.Context(), nil, multi, now, 10*time.Second); err != nil ||
			gotWait != 8*time.Second {
			t.Fatalf("wait=%v err=%v", gotWait, err)
		}
	})

	t.Run("exceeds period", func(t *testing.T) {
		_, err := waitForMinValidity(t.Context(), nil, items, time.Unix(0, 0), 31*time.Second)
		if err == nil || !strings.Contains(err.Error(), "exceeds account period") {
			t.Fatalf("expected period error, got %v", err)
		}
	})

	t.Run("context canceled", func(t *testing.T) {
		sleepFunc = func(context.Context, time.Duration) error {
			return context.Canceled
		}

		_, err := waitForMinValidity(t.Context(), nil, items, time.Unix(27, 0), 5*time.Second)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	})
}

func TestDefaultAction_SmartCopyFlags(t *testing.T) {
	origNow, origSleep, origClip := nowFunc, sleepFunc, writeClipboard
	defer func() {
		nowFunc, sleepFunc, writeClipboard = origNow, origSleep, origClip
	}()

	tmp := t.TempDir()
	dataHome := filepath.Join(tmp, "data")
	configHome := filepath.Join(tmp, "config")
	cfgDir := filepath.Join(configHome, "fob")

	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", tmp)
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("FOB_PASS", "test-master-password")
	xdg.Reload()
	t.Cleanup(xdg.Reload)

	run := func(stdin string, args ...string) (string, error) {
		var out, errBuf bytes.Buffer

		origStdin := os.Stdin

		if stdin != "" {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}

			_, _ = w.WriteString(stdin)
			_ = w.Close()
			os.Stdin = r

			defer func() {
				os.Stdin = origStdin
				_ = r.Close()
			}()
		}

		cliApp := CreateCLIApp(strings.NewReader(stdin), &out, &errBuf)
		err := cliApp.Run(t.Context(), append([]string{"fob"}, args...))

		return out.String(), err
	}

	if _, err := run(testCopySecret+"\n", "new", "github:work"); err != nil {
		t.Fatalf("enroll failed: %v", err)
	}

	var copied string

	writeClipboard = func(text string) error {
		copied = text
		return nil
	}

	now := time.Unix(27, 0) // 3s remaining
	nowFunc = func() time.Time { return now }

	var waited time.Duration

	sleepFunc = func(_ context.Context, d time.Duration) error {
		waited = d
		now = now.Add(d)

		return nil
	}

	wantCur, err := otp.GenerateTOTPAt(testCopySecret, 30, 6, nil, time.Unix(27, 0))
	if err != nil {
		t.Fatal(err)
	}

	wantNext, err := otp.GenerateTOTPAt(testCopySecret, 30, 6, nil, time.Unix(30, 0))
	if err != nil {
		t.Fatal(err)
	}

	// Missing query errors
	for _, flag := range []string{"--next", "--min-validity=10s"} {
		if _, err := run("", flag); !errors.Is(err, errFlagNeedsQuery) {
			t.Errorf("%s without query: got %v, want %v", flag, err, errFlagNeedsQuery)
		}
	}

	// Negative min-validity rejected
	if _, err := run("", testGitHubIssuer, "--min-validity=-1s"); !errors.Is(
		err,
		errInvalidMinValidity,
	) {
		t.Errorf("negative min-validity: got %v, want %v", err, errInvalidMinValidity)
	}

	// Default min_validity is 5s -> waits when < 5s remaining
	copied, waited = "", 0
	if _, err := run("", testGitHubIssuer, "-c"); err != nil || copied != wantNext ||
		waited != 3*time.Second {
		t.Fatalf("default copy: err=%v copied=%q want=%q waited=%v", err, copied, wantNext, waited)
	}

	// CLI --next copies next code immediately without waiting
	now = time.Unix(27, 0)

	copied, waited = "", 0
	if _, err := run("", testGitHubIssuer, "-c", "--next"); err != nil || copied != wantNext ||
		waited != 0 {
		t.Fatalf("next copy: err=%v copied=%q want=%q waited=%v", err, copied, wantNext, waited)
	}

	// CLI -r --min-validity 10s waits until code has >= 10s remaining
	now = time.Unix(27, 0)
	waited = 0

	out, err := run("", testGitHubIssuer, "-r", "--min-validity", "10s")
	if err != nil || strings.TrimSpace(out) != wantNext || waited != 3*time.Second {
		t.Fatalf("min-validity: err=%v out=%q want=%q waited=%v", err, out, wantNext, waited)
	}

	// Configure min_validity: 0 -> fob github -c does not wait
	cfgPath := filepath.Join(cfgDir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("min_validity: 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	now = time.Unix(27, 0)
	copied, waited = "", 0

	if _, err := run("", testGitHubIssuer, "-c"); err != nil || copied != wantCur || waited != 0 {
		t.Fatalf(
			"disabled smart copy: err=%v copied=%q want=%q waited=%v",
			err,
			copied,
			wantCur,
			waited,
		)
	}

	// Re-enable min_validity: 5s and verify explicit --min-validity 0s overrides it
	if err := os.WriteFile(cfgPath, []byte("min_validity: 5s\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	now = time.Unix(27, 0)
	copied, waited = "", 0

	if _, err := run("", testGitHubIssuer, "-c", "--min-validity", "0s"); err != nil ||
		copied != wantCur ||
		waited != 0 {
		t.Fatalf("override copy: err=%v copied=%q want=%q waited=%v", err, copied, wantCur, waited)
	}
}

func TestDefaultAction_MatcherAndExitCodes(t *testing.T) {
	tmp := t.TempDir()
	dataHome := filepath.Join(tmp, "data")
	configHome := filepath.Join(tmp, "config")

	if err := os.MkdirAll(filepath.Join(configHome, "fob"), 0o700); err != nil {
		t.Fatal(err)
	}

	t.Setenv("HOME", tmp)
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("FOB_PASS", "test-master-password")
	xdg.Reload()
	t.Cleanup(xdg.Reload)

	const appName = "fob"

	run := func(stdin string, args ...string) (string, error) {
		var out, errBuf bytes.Buffer

		origStdin := os.Stdin

		if stdin != "" {
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}

			_, _ = w.WriteString(stdin)
			_ = w.Close()
			os.Stdin = r

			defer func() {
				os.Stdin = origStdin
				_ = r.Close()
			}()
		}

		cliApp := CreateCLIApp(strings.NewReader(stdin), &out, &errBuf)
		err := cliApp.Run(t.Context(), append([]string{appName}, args...))

		return out.String(), err
	}

	if _, err := run(testCopySecret+"\n", "new", "GitHub:work"); err != nil {
		t.Fatalf("enroll work failed: %v", err)
	}

	if _, err := run("MFRGGZDFMZTWQ2LK\n", "new", "github:personal"); err != nil {
		t.Fatalf("enroll personal failed: %v", err)
	}

	// Case-insensitive issuer query prints both matches.
	out, err := run("", "GITHUB")
	if err != nil {
		t.Fatalf("case-insensitive issuer query failed: %v", err)
	}

	if !strings.Contains(out, "GitHub:work") || !strings.Contains(out, "github:personal") {
		t.Fatalf("expected both accounts in output, got %q", out)
	}

	// Case-insensitive exact label resolves cleanly for --raw.
	if _, err := run("", "github:WORK", "--raw"); err != nil {
		t.Fatalf("case-insensitive exact label --raw failed: %v", err)
	}

	// Ambiguous match returns exit code 3 and lists candidates.
	for _, args := range [][]string{
		{testGitHubIssuer, "--raw"},
		{testGitHubIssuer, "--copy"},
		{"rm", testGitHubIssuer, "--force"},
	} {
		_, err := run("", args...)
		if got := apperr.ExitCodeOf(err); got != exitAmbiguous {
			t.Errorf("%v: exit code = %d, want %d (err=%v)", args, got, exitAmbiguous, err)
		}

		if err == nil || !strings.Contains(err.Error(), "GitHub:work") ||
			!strings.Contains(err.Error(), "github:personal") {
			t.Errorf("%v: expected candidates in error, got %v", args, err)
		}
	}

	// No match (including fuzzy query) returns exit code 2.
	for _, args := range [][]string{{"nonexistent"}, {"ghwk"}, {"rm", "git", "--force"}} {
		_, err := run("", args...)
		if got := apperr.ExitCodeOf(err); got != exitNoMatch {
			t.Errorf("%v: exit code = %d, want %d (err=%v)", args, got, exitNoMatch, err)
		}
	}

	// --json requires a query and cannot be combined with --raw.
	if _, err := run("", "--json"); err == nil {
		t.Error("expected --json without query to fail")
	}

	if _, err := run("", "github:work", "--json", "--raw"); err == nil {
		t.Error("expected --json with --raw to fail")
	}

	// Single match --json returns one object with no secret.
	singleJSON, err := run("", "github:work", "--json")
	if err != nil {
		t.Fatalf("single --json failed: %v", err)
	}

	if !strings.Contains(singleJSON, `"issuer": "GitHub"`) ||
		!strings.Contains(singleJSON, `"account": "work"`) ||
		!strings.Contains(singleJSON, `"code":`) ||
		!strings.Contains(singleJSON, `"period": 30`) ||
		!strings.Contains(singleJSON, `"remaining":`) ||
		strings.Contains(singleJSON, "secret") ||
		strings.Contains(singleJSON, testCopySecret) {
		t.Fatalf("unexpected single --json output:\n%s", singleJSON)
	}

	// Multiple matches --json returns a JSON array with no secrets.
	multiJSON, err := run("", "github", "--json")
	if err != nil {
		t.Fatalf("multi --json failed: %v", err)
	}

	if !strings.HasPrefix(strings.TrimSpace(multiJSON), "[") ||
		!strings.Contains(multiJSON, `"issuer": "GitHub"`) ||
		!strings.Contains(multiJSON, `"issuer": "github"`) ||
		strings.Contains(multiJSON, "secret") ||
		strings.Contains(multiJSON, testCopySecret) {
		t.Fatalf("unexpected multi --json output:\n%s", multiJSON)
	}
}
