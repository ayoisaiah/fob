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
	"github.com/ayoisaiah/fob/internal/config"

	"github.com/adrg/xdg"
	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/backup"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
)

func TestStratumExportTerminal(t *testing.T) {
	t.Parallel()

	tty, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("pseudo-terminal unavailable: %v", err)
	}

	t.Cleanup(func() { _ = tty.Close() })

	cmd := &cli.Command{Writer: tty}

	format := backup.Format{Name: backup.FormatStratum}
	if err := validateExportTerminal(cmd, &format, true); !errors.Is(err, errBinaryExportTTY) {
		t.Errorf("encrypted Stratum export to terminal: %v", err)
	}
}

func TestPlaintextExportTerminal(t *testing.T) {
	t.Parallel()

	tty, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("pseudo-terminal unavailable: %v", err)
	}

	t.Cleanup(func() { _ = tty.Close() })

	format := backup.Format{Name: backup.FormatOTPAuth}

	for _, tc := range []struct {
		wantErr error
		name    string
		args    []string
	}{
		{name: "no flags", args: nil, wantErr: errPlaintextExportTTY},
		{name: "force does not bypass tty guard", args: []string{"--force"}, wantErr: errPlaintextExportTTY},
		{name: "allow-tty bypasses tty guard", args: []string{"--allow-tty"}, wantErr: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cmd := newExportCmd()
			cmd.Writer = tty
			cmd.Action = func(_ context.Context, c *cli.Command) error {
				return validateExportTerminal(c, &format, false)
			}

			got := cmd.Run(context.Background(), append([]string{"export"}, tc.args...))
			if !errors.Is(got, tc.wantErr) {
				t.Fatalf("validateExportTerminal(%v) = %v, want %v", tc.args, got, tc.wantErr)
			}
		})
	}
}

func TestExportChecksDestinationBeforeUnlock(t *testing.T) {
	// Not parallel because config loading reads XDG env vars.
	tmp := t.TempDir()
	t.Cleanup(xdg.Reload)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("FOB_PASS", "")
	t.Setenv("FOB_VAULT", "")
	xdg.Reload()

	vaultPath := filepath.Join(tmp, "data", config.AppName, config.VaultFilename)
	if err := os.MkdirAll(filepath.Dir(vaultPath), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(vaultPath, []byte("vault"), 0o600); err != nil {
		t.Fatal(err)
	}

	existingDir := filepath.Join(tmp, "dir")
	if err := os.MkdirAll(existingDir, 0o700); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		wantErr error
		name    string
		outPath string
	}{
		{name: "vault path", outPath: vaultPath, wantErr: errExportToVaultFile},
		{name: "existing directory", outPath: existingDir, wantErr: errExportDestIsDir},
		{
			name:    "missing parent directory",
			outPath: filepath.Join(tmp, "missing", "out.fob"),
			wantErr: os.ErrNotExist,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := newExportCmd()

			got := cmd.Run(context.Background(), []string{"export", "--output", tc.outPath})
			if !errors.Is(got, tc.wantErr) {
				t.Fatalf("export --output %q = %v, want %v", tc.outPath, got, tc.wantErr)
			}
		})
	}
}

func TestExitCodeOf(t *testing.T) {
	t.Parallel()

	cases := []struct {
		err  error
		name string
		want int
	}{
		{name: "nil", err: nil, want: 0},
		{
			name: "wrapped usage error",
			err:  errImportPathPrefix.Fmt("file").Wrap(errRemoveUsage),
			want: 7,
		},
		{name: "generic error", err: errors.New("boom"), want: 1},
		{name: "no match", err: errServiceNotFound("x"), want: 2},
		{name: "ambiguous", err: errAmbiguousMatch("x", "a, b"), want: 3},
		{
			name: "cancelled",
			err:  errEnrollmentCancelled,
			want: 4,
		},
		{name: "unlock failed", err: vault.ErrUnlockFailed, want: 5},
		{name: "keychain unavailable", err: vault.ErrKeychainUnavailable, want: 5},
		{name: "keychain timeout", err: vault.ErrKeychainTimeout, want: 5},
		{name: "no vault", err: errNoVault("default"), want: 6},
		{name: "usage error", err: errRemoveUsage, want: 7},
		{name: "pin needs yandex", err: errPINNeedsYandex, want: 7},
		{name: "digits positive", err: errDigitsPositive, want: 7},
		{name: "period positive", err: errPeriodPositive, want: 7},
		{name: "counter needs hotp", err: errCounterNeedsHOTP, want: 7},
		{name: "hotp no period", err: errHOTPNoPeriod, want: 7},
		{name: "algo needs hotp", err: errAlgoNeedsHOTP, want: 7},
		{name: "invalid hotp counter", err: errInvalidHOTPCounter, want: 7},
		{name: "import stdin multi", err: errImportStdinMulti, want: 7},
		{name: "import multi non-qr", err: errImportMultiNonQR.Fmt("a.json"), want: 7},
		{name: "binary export tty", err: errBinaryExportTTY.Fmt("stratum"), want: 7},
		{name: "interactive select tty", err: errInteractiveSelectTTY, want: 7},
		{name: "min validity exceeds", err: errMinValidityExceeds.Fmt("40s", 30), want: 7},
		{name: "no tty", err: ErrNoTTY, want: 7},
		{name: "vault busy", err: vault.ErrVaultBusy, want: 8},
		{name: "vault changed", err: vault.ErrVaultChanged, want: 8},
		{name: "interrupted", err: context.Canceled, want: 130},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := exitCodeOf(tc.err); got != tc.want {
				t.Errorf("exitCodeOf(%v) = %d, want %d", tc.err, got, tc.want)
			}
		})
	}
}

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

	t.Run("recheck mixed periods after waiting", func(t *testing.T) {
		now := time.Unix(25, 0)
		nowFunc = func() time.Time { return now }
		sleepFunc = func(_ context.Context, d time.Duration) error { now = now.Add(d); return nil }
		multi := []account.Entry{{Period: 30}, {Period: 35}}

		got, err := waitForMinValidity(t.Context(), nil, multi, now, 10*time.Second)
		if err != nil || got.Unix() != 35 {
			t.Fatalf("got %v, %v", got, err)
		}

		now = time.Unix(1, 0)
		if _, err := waitForMinValidity(t.Context(), nil, multi, now, 30*time.Second); err == nil ||
			now.Unix() > 36 {
			t.Fatal("expected bounded wait for incompatible windows")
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

func TestSleepWithCountdown(t *testing.T) {
	origNow, origSleep := nowFunc, sleepFunc
	defer func() { nowFunc, sleepFunc = origNow, origSleep }()

	countdown := []string{"Waiting 3s", "Waiting 2s", "Waiting 1s"}

	tests := []struct {
		wantErr   error
		name      string
		wantSteps []time.Duration
		wantMsgs  []string
		wait      time.Duration
		oversleep time.Duration
		cancelAt  int
		isTTY     bool
	}{
		{
			name:      "tty counts down fractional wait and clears line",
			wait:      2400 * time.Millisecond,
			isTTY:     true,
			wantSteps: []time.Duration{time.Second, time.Second, 400 * time.Millisecond},
			wantMsgs:  countdown,
		},
		{
			name:      "tty compensates for late wakeups",
			wait:      3 * time.Second,
			oversleep: time.Millisecond,
			isTTY:     true,
			wantSteps: []time.Duration{time.Second, time.Second, 998 * time.Millisecond},
			wantMsgs:  countdown,
		},
		{
			name:      "tty clears line when canceled mid-countdown",
			wait:      3 * time.Second,
			isTTY:     true,
			cancelAt:  2,
			wantSteps: []time.Duration{time.Second, time.Second},
			wantMsgs:  countdown[:2],
			wantErr:   context.Canceled,
		},
		{
			name:      "non-tty prints once and sleeps full wait",
			wait:      3 * time.Second,
			isTTY:     false,
			wantSteps: []time.Duration{3 * time.Second},
			wantMsgs:  countdown[:1],
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var steps []time.Duration

			now := time.Unix(0, 0)
			nowFunc = func() time.Time { return now }
			sleepFunc = func(_ context.Context, d time.Duration) error {
				steps = append(steps, d)

				now = now.Add(d + tc.oversleep)
				if tc.cancelAt > 0 && len(steps) == tc.cancelAt {
					return context.Canceled
				}

				return nil
			}

			var buf bytes.Buffer

			err := sleepWithCountdown(t.Context(), &buf, tc.wait, tc.isTTY)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}

			if len(steps) != len(tc.wantSteps) {
				t.Fatalf("steps = %v, want %v", steps, tc.wantSteps)
			}

			for i := range steps {
				if steps[i] != tc.wantSteps[i] {
					t.Fatalf("step[%d] = %v, want %v", i, steps[i], tc.wantSteps[i])
				}
			}

			out := buf.String()
			for _, msg := range tc.wantMsgs {
				if !strings.Contains(out, msg) {
					t.Fatalf("output %q missing %q", out, msg)
				}
			}

			if tc.isTTY && !strings.HasSuffix(out, "\r\033[K") {
				t.Fatalf("expected trailing line clear, got %q", out)
			}

			if !tc.isTTY && strings.Count(out, "\n") != 1 {
				t.Fatalf("expected single line on non-tty, got %q", out)
			}
		})
	}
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

	t.Cleanup(xdg.Reload)
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("FOB_PASS", "test-master-password")
	xdg.Reload()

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
		if _, err := run("", "code", flag); err == nil {
			t.Errorf("code %s without query: expected error", flag)
		}
	}

	// Negative min-validity rejected
	if _, err := run("", "code", testGitHubIssuer, "--min-validity=-1s"); !errors.Is(
		err,
		errInvalidMinValidity,
	) {
		t.Errorf("negative min-validity: got %v, want %v", err, errInvalidMinValidity)
	}

	// Default min_validity is 5s -> waits when < 5s remaining
	copied, waited = "", 0
	if _, err := run("", "code", testGitHubIssuer, "-c"); err != nil || copied != wantNext ||
		waited != 3*time.Second {
		t.Fatalf("default copy: err=%v copied=%q want=%q waited=%v", err, copied, wantNext, waited)
	}

	// CLI --next copies next code immediately without waiting
	now = time.Unix(27, 0)

	copied, waited = "", 0
	if _, err := run("", "code", testGitHubIssuer, "-c", "--next"); err != nil ||
		copied != wantNext ||
		waited != 0 {
		t.Fatalf("next copy: err=%v copied=%q want=%q waited=%v", err, copied, wantNext, waited)
	}

	// CLI --next reports when the next code starts and expires.
	nextText, err := run("", "code", testGitHubIssuer, "--next")
	if err != nil || !strings.Contains(nextText, "in 3s") {
		t.Fatalf("next text: err=%v out=%q, want 'in 3s'", err, nextText)
	}

	nextJSON, err := run("", "code", testGitHubIssuer, "--next", "--json")
	if err != nil ||
		!strings.Contains(nextJSON, `"starts_in": 3`) ||
		!strings.Contains(nextJSON, `"remaining": 33`) {
		t.Fatalf("next json: err=%v out=%s", err, nextJSON)
	}

	// CLI -r --min-validity 10s waits until code has >= 10s remaining
	now = time.Unix(27, 0)
	waited = 0

	out, err := run("", "code", testGitHubIssuer, "-r", "--min-validity", "10s")
	if err != nil || strings.TrimSpace(out) != wantNext || waited != 3*time.Second {
		t.Fatalf("min-validity: err=%v out=%q want=%q waited=%v", err, out, wantNext, waited)
	}

	// Configure min_validity: 0 -> fob code github -c does not wait
	cfgPath := filepath.Join(cfgDir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("min_validity: 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	now = time.Unix(27, 0)
	copied, waited = "", 0

	if _, err := run("", "code", testGitHubIssuer, "-c"); err != nil || copied != wantCur ||
		waited != 0 {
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

	if _, err := run("", "code", testGitHubIssuer, "-c", "--min-validity", "0s"); err != nil ||
		copied != wantCur ||
		waited != 0 {
		t.Fatalf("override copy: err=%v copied=%q want=%q waited=%v", err, copied, wantCur, waited)
	}

	out, err = run(testTUISecret+"\n", "new", "--type", "hotp", "token")
	if err != nil {
		t.Fatal(err)
	}

	first, genErr := otp.GenerateHOTP(testTUISecret, 0, 6, account.AlgoSHA1.HashFunc())
	if genErr != nil || strings.TrimSpace(out) != first || copied != first {
		t.Fatal("enrollment should print and copy the initial HOTP code")
	}

	writeClipboard = func(string) error { return errClipboardWrite }

	if _, err := run("", "code", "--copy", "token"); !errors.Is(err, errClipboardWrite) {
		t.Fatalf("copy error: %v", err)
	}

	out, err = run("", "code", "--raw", "token")

	second, genErr := otp.GenerateHOTP(testTUISecret, 1, 6, account.AlgoSHA1.HashFunc())
	if err != nil || genErr != nil || strings.TrimSpace(out) != second {
		t.Fatalf("failed copy consumed counter: %v", err)
	}

	const yandexSecret = "GEZDGNBVGY3TQOJQGEZDGNBVGY"

	if _, err := run(yandexSecret+"\n", "new", "--type", "steam", "games"); err != nil {
		t.Fatal(err)
	}

	out, err = run("", "code", "--raw", "games")
	if err != nil || len(strings.TrimSpace(out)) != otp.SteamDigits {
		t.Fatalf("Steam defaults: %v", err)
	}

	if _, err := run("", "edit", "games", "--type", "hotp", "--counter", "42"); err == nil {
		t.Fatal("unconfirmed edit succeeded")
	}

	if _, err := run("", "edit", "games", "--type", "hotp", "--counter", "42", "--yes"); err != nil {
		t.Fatal(err)
	}

	out, err = run("", "code", "--raw", "games")

	want, genErr := otp.GenerateHOTP(yandexSecret, 42, 6, account.AlgoSHA1.HashFunc())
	if genErr != nil || err != nil || strings.TrimSpace(out) != want {
		t.Fatal("HOTP edit did not persist")
	}

	if _, err := run("", "edit", "games", "--type", "yandex", "--pin", "0123", "--yes"); err != nil {
		t.Fatal(err)
	}

	if _, err := run("", "edit", "games", "--counter", "1", "--yes"); err == nil {
		t.Fatal("counter accepted for Yandex")
	}

	out, err = run("", "code", "--raw", "games")

	want, genErr = otp.GenerateYandexAt(yandexSecret, "0123", 30, 8, now)
	if genErr != nil || err != nil || strings.TrimSpace(out) != want {
		t.Fatal("Yandex PIN or defaults did not persist")
	}
}

const appName = "fob"

func TestDefaultAction_MatcherAndExitCodes(t *testing.T) {
	tmp := t.TempDir()
	dataHome := filepath.Join(tmp, "data")
	configHome := filepath.Join(tmp, "config")

	if err := os.MkdirAll(filepath.Join(configHome, "fob"), 0o700); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(xdg.Reload)
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("FOB_PASS", "test-master-password")
	xdg.Reload()

	const cmdCode = "code"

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
	out, err := run("", cmdCode, "GITHUB")
	if err != nil {
		t.Fatalf("case-insensitive issuer query failed: %v", err)
	}

	if !strings.Contains(out, "GitHub:work") || !strings.Contains(out, "github:personal") {
		t.Fatalf("expected both accounts in output, got %q", out)
	}

	// Case-insensitive exact label resolves cleanly for --raw.
	if _, err := run("", cmdCode, "github:WORK", "--raw"); err != nil {
		t.Fatalf("case-insensitive exact label --raw failed: %v", err)
	}

	// Ambiguous match returns exit code 3 and lists candidates.
	for _, args := range [][]string{
		{cmdCode, testGitHubIssuer, "--raw"},
		{cmdCode, testGitHubIssuer, "--copy"},
		{"rm", testGitHubIssuer, "--yes"},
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
	for _, args := range [][]string{
		{cmdCode, "nonexistent"},
		{cmdCode, "ghwk"},
		{"rm", "git", "--yes"},
	} {
		_, err := run("", args...)
		if got := apperr.ExitCodeOf(err); got != exitNoMatch {
			t.Errorf("%v: exit code = %d, want %d (err=%v)", args, got, exitNoMatch, err)
		}
	}

	// --json requires a query and cannot be combined with --raw.
	if _, err := run("", "code", "--json"); err == nil {
		t.Error("expected --json without query to fail")
	}

	if _, err := run("", "code", "github:work", "--json", "--raw"); err == nil {
		t.Error("expected --json with --raw to fail")
	}

	// Single match --json always returns a JSON array with no secret.
	singleJSON, err := run("", "code", "github:work", "--json")
	if err != nil {
		t.Fatalf("single --json failed: %v", err)
	}

	if !strings.HasPrefix(strings.TrimSpace(singleJSON), "[") ||
		!strings.Contains(singleJSON, `"issuer": "GitHub"`) ||
		!strings.Contains(singleJSON, `"account": "work"`) ||
		!strings.Contains(singleJSON, `"code":`) ||
		!strings.Contains(singleJSON, `"period": 30`) ||
		!strings.Contains(singleJSON, `"remaining":`) ||
		strings.Contains(singleJSON, "secret") ||
		strings.Contains(singleJSON, testCopySecret) {
		t.Fatalf("unexpected single --json output:\n%s", singleJSON)
	}

	// Multiple matches --json returns a JSON array with no secrets.
	multiJSON, err := run("", "code", "github", "--json")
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

func TestCodeHOTPCounterRuleAndCLIClipboardClear(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(xdg.Reload)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("FOB_PASS", "test-pass")
	xdg.Reload()

	var (
		copied      string
		clearedCode string
		clearedWait time.Duration
	)

	run := func(stdin string, args ...string) error {
		t.Helper()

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

		app := CreateCLIApp(strings.NewReader(stdin), &out, &errBuf)

		return app.Run(t.Context(), append([]string{appName}, args...))
	}

	err := run(
		testTUISecret+"\n",
		"new",
		"--type",
		"hotp",
		"--counter",
		"18446744073709551615",
		"otp:one",
	)
	if !errors.Is(err, errInvalidHOTPCounter) {
		t.Fatalf("exhausted HOTP counter: %v", err)
	}

	if err := run(testTUISecret+"\n", "new", "--type", "hotp", "otp:one"); err != nil {
		t.Fatal(err)
	}

	if err := run("MFRGGZDFMZTWQ2LK\n", "new", "--type", "hotp", "otp:two"); err != nil {
		t.Fatal(err)
	}

	// Plain display of multiple HOTP entries must not advance either counter.
	if err := run("", "code", "otp"); err != nil {
		t.Fatalf("code otp failed: %v", err)
	}

	cfg, err := config.Load("default")
	if err != nil {
		t.Fatal(err)
	}

	v, err := vault.OpenExisting(cfg.Paths.Vault, "test-pass")
	if err != nil {
		t.Fatal(err)
	}

	for _, label := range []string{"otp:one", "otp:two"} {
		if it, ok := v.Get(label); !ok || it.Counter != 1 {
			t.Fatalf("%s counter after enrollment and display = %d, want 1", label, it.Counter)
		}
	}

	v.Lock()

	origWrite := writeClipboard
	origSched := scheduleClipboardClear
	writeClipboard = func(s string) error {
		copied = s
		return nil
	}
	scheduleClipboardClear = func(code string, delay time.Duration) error {
		clearedCode = code
		clearedWait = delay

		return nil
	}

	t.Cleanup(func() {
		writeClipboard = origWrite
		scheduleClipboardClear = origSched
	})

	// --copy on a single match must advance its counter and schedule clipboard clear.
	if err := run("", "code", "--copy", "otp:one"); err != nil {
		t.Fatalf("code --copy otp:one failed: %v", err)
	}

	if clearedCode == "" || clearedCode != copied || clearedWait != config.DefaultClipboardClear {
		t.Fatalf(
			"expected clipboard clear scheduled for %q (%s), got %q (%s)",
			copied,
			config.DefaultClipboardClear,
			clearedCode,
			clearedWait,
		)
	}

	v, err = vault.OpenExisting(cfg.Paths.Vault, "test-pass")
	if err != nil {
		t.Fatal(err)
	}
	defer v.Lock()

	if it, ok := v.Get("otp:one"); !ok || it.Counter != 2 {
		t.Fatalf("otp:one counter = %d, want 2", it.Counter)
	}

	if it, ok := v.Get("otp:two"); !ok || it.Counter != 1 {
		t.Fatalf("otp:two counter = %d, want 1", it.Counter)
	}
}

const testNewCommand = "new"

func setupEnrollment(t *testing.T) {
	t.Helper()
	t.Cleanup(xdg.Reload)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("FOB_PASS", "test-password")
	t.Setenv("FOB_VAULT", "")
	t.Setenv("NO_COLOR", "1")
	xdg.Reload()

	origNow, origSleep := nowFunc, sleepFunc
	origWrite, origSched := writeClipboard, scheduleClipboardClear

	t.Cleanup(func() {
		nowFunc, sleepFunc = origNow, origSleep
		writeClipboard, scheduleClipboardClear = origWrite, origSched
	})

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	origStdin := os.Stdin
	os.Stdin = r

	t.Cleanup(func() {
		os.Stdin = origStdin
		_ = r.Close()
	})

	if _, err := w.WriteString(testCopySecret + "\n"); err != nil {
		t.Fatal(err)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestNewCopiesCodeToClipboard(t *testing.T) {
	for _, tc := range []struct {
		writeErr error
		name     string
	}{
		{name: "copies and schedules clear"},
		{name: "warns when unavailable", writeErr: errClipboardWrite},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupEnrollment(t)

			now := time.Unix(29, 0)
			nowFunc = func() time.Time { return now }

			var (
				waited, clearWait time.Duration
				copied, cleared   string
			)

			sleepFunc = func(_ context.Context, d time.Duration) error {
				waited += d
				now = now.Add(d)

				return nil
			}
			writeClipboard = func(s string) error {
				copied = s
				return tc.writeErr
			}
			scheduleClipboardClear = func(s string, d time.Duration) error {
				cleared, clearWait = s, d
				return nil
			}

			var out, errBuf bytes.Buffer

			cmd := CreateCLIApp(os.Stdin, &out, &errBuf)
			if err := cmd.Run(t.Context(), []string{appName, testNewCommand, testGitHubWork}); err != nil {
				t.Fatal(err)
			}

			want, err := otp.GenerateTOTPAt(testCopySecret, 30, 6, nil, time.Unix(30, 0))
			if err != nil {
				t.Fatal(err)
			}

			if waited != time.Second || !strings.Contains(errBuf.String(), "Waiting 1s") {
				t.Errorf("expected one second wait, got %v and %q", waited, errBuf.String())
			}

			if out.String() != want+"\n" || copied != want {
				t.Error("stdout and clipboard should receive the raw next-window code")
			}

			message := "✓ Added " + testGitHubWork
			if tc.writeErr != nil {
				message += "\nwarning: could not copy code to clipboard: " + tc.writeErr.Error()
			} else {
				message += " — code copied to clipboard"
			}

			if !strings.HasSuffix(errBuf.String(), message+"\n") {
				t.Errorf("unexpected enrollment message: %q", errBuf.String())
			}

			if tc.writeErr != nil {
				if cleared != "" {
					t.Error("scheduled clear after failed clipboard write")
				}
			} else if cleared != want || clearWait != config.DefaultClipboardClear {
				t.Error("expected a scheduled clear for the copied code")
			}
		})
	}
}

func TestNewWaitFailureDoesNotSave(t *testing.T) {
	for _, tc := range []struct {
		wantErr error
		name    string
		period  string
	}{
		{name: "period too short", period: "3", wantErr: errMinValidityExceeds},
		{name: "canceled wait", period: "30", wantErr: context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupEnrollment(t)

			nowFunc = func() time.Time { return time.Unix(29, 0) }
			sleepFunc = func(context.Context, time.Duration) error { return context.Canceled }

			var out, errBuf bytes.Buffer

			cmd := CreateCLIApp(os.Stdin, &out, &errBuf)

			err := cmd.Run(
				t.Context(),
				[]string{appName, testNewCommand, "--period", tc.period, testGitHubWork},
			)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v", err, tc.wantErr)
			}

			cfg, err := config.Load("default")
			if err != nil {
				t.Fatal(err)
			}

			if vault.Exists(cfg.Paths.Vault) || out.Len() != 0 {
				t.Error("failed wait should neither persist an account nor emit a code")
			}
		})
	}
}

func TestNewReturnsOutputError(t *testing.T) {
	setupEnrollment(t)

	out, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}

	if err := out.Close(); err != nil {
		t.Fatal(err)
	}

	var errBuf bytes.Buffer

	cmd := CreateCLIApp(os.Stdin, out, &errBuf)

	err = cmd.Run(t.Context(), []string{appName, testNewCommand, "--type", "hotp", testGitHubWork})
	if !errors.Is(err, os.ErrClosed) {
		t.Fatalf("expected stdout write failure, got %v", err)
	}
}
