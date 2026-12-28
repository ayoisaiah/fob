package app_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/adrg/xdg"

	"github.com/ayoisaiah/fob/app"
	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/config"
)

const testOSWindows = "windows"

func TestV040CLIContract(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("NO_COLOR", "1")
	t.Setenv("FOB_PASS", "master-pass")
	xdg.Reload()
	t.Cleanup(xdg.Reload)

	run := func(stdin string, args ...string) (stdout, stderr string, err error) {
		t.Helper()

		var outBuf, errBuf bytes.Buffer

		origStdin := os.Stdin

		if stdin != "" {
			r, w, pipeErr := os.Pipe()
			if pipeErr != nil {
				t.Fatal(pipeErr)
			}

			_, _ = w.WriteString(stdin)
			_ = w.Close()
			os.Stdin = r

			defer func() {
				os.Stdin = origStdin
				_ = r.Close()
			}()
		}

		cliApp := app.CreateCLIApp(strings.NewReader(stdin), &outBuf, &errBuf)
		err = cliApp.Run(t.Context(), append([]string{config.AppName}, args...))

		return outBuf.String(), errBuf.String(), err
	}

	// 1. Secret as argument is rejected without leaking the secret (exit code 7).
	secret := "JBSWY3DPEHPK3PXP"
	if _, _, err := run("", "new", "github:work", secret); err == nil {
		t.Fatal("expected secret as argument to fail")
	} else {
		if strings.Contains(err.Error(), secret) {
			t.Fatalf("error leaked secret: %v", err)
		}

		if got := apperr.ExitCodeOf(err); got != 7 {
			t.Fatalf("secret-as-arg exit code = %d, want 7 (err=%v)", got, err)
		}
	}

	// Missing vault returns exit code 6 for code lookup, and [] for ls --json.
	if _, _, err := run("", "code", "ls"); apperr.ExitCodeOf(err) != 6 {
		t.Fatalf("no-vault exit code = %d, want 6 (err=%v)", apperr.ExitCodeOf(err), err)
	}

	if out, _, err := run("", "ls", "--json"); err != nil || strings.TrimSpace(out) != "[]" {
		t.Fatalf("no-vault ls --json = (%q, %v), want (\"[]\", nil)", out, err)
	}

	// Usage errors and unknown subcommands return exit code 7 (never 3).
	const (
		cmdVault  = "vault"
		cmdTypo   = "typo"
		cmdLS     = "ls"
		cmdConfig = "config"
		argExtra  = "extra"
		argWork   = "work"
		argGitHub = "github"
	)

	for _, args := range [][]string{
		{"qr"},
		{"qr", argGitHub, argExtra},
		{"rm", "--yes", "github:work", "other"},
		{"code", argGitHub, argWork, "--raw"},
		{cmdLS, argGitHub},
		{cmdLS, "--privacy"},
		{"export", "--search"},
		{cmdVault, cmdLS, argExtra},
		{cmdConfig, "path", argExtra},
		{cmdConfig, "check", argExtra},
		{cmdConfig, "init", argExtra},
		{cmdConfig, "edit", argExtra},
		{argGitHub},
		{argGitHub, argWork},
		{cmdVault, cmdTypo},
		{cmdConfig, cmdTypo},
		{cmdVault, "keychain", cmdTypo},
	} {
		if _, _, err := run("", args...); apperr.ExitCodeOf(err) != 7 {
			t.Fatalf("%v exit code = %d, want 7 (err=%v)", args, apperr.ExitCodeOf(err), err)
		}
	}

	// 2. Enroll an account named "ls" via stdin and look it up via `fob code ls`.
	if _, _, err := run(secret+"\n", "new", "ls"); err != nil {
		t.Fatalf("enroll ls failed: %v", err)
	}

	out, _, err := run("", "code", "ls", "--raw")
	if err != nil || len(strings.TrimSpace(out)) != 6 {
		t.Fatalf("fob code ls --raw: out=%q err=%v", out, err)
	}

	// 3. Wrong password returns exit code 5.
	t.Setenv("FOB_PASS", "wrong-pass")

	if _, _, err := run("", "ls"); apperr.ExitCodeOf(err) != 5 {
		t.Fatalf("wrong password exit code = %d, want 5 (err=%v)", apperr.ExitCodeOf(err), err)
	}

	// 4. --password-file checks 0600 on Unix and unlocks when valid.
	t.Setenv("FOB_PASS", "")

	pwFile := filepath.Join(tmp, "pass.txt")
	if err := os.WriteFile(pwFile, []byte("master-pass\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if out, _, err := run("", "--password-file", pwFile, "ls"); err != nil ||
		strings.TrimSpace(out) != "ls" {
		t.Fatalf("--password-file 0600 failed: out=%q err=%v", out, err)
	}

	if runtime.GOOS != testOSWindows {
		if err := os.Chmod(pwFile, 0o644); err != nil {
			t.Fatal(err)
		}

		if _, _, err := run("", "--password-file", pwFile, "ls"); err == nil ||
			!strings.Contains(err.Error(), "0600") {
			t.Fatalf("expected insecure permission error for 0644, got %v", err)
		}
	}

	// 5. --password-stdin unlocks vault and rejects conflict with stdin import/new.
	if out, _, err := run("master-pass\n", "--password-stdin", "ls"); err != nil ||
		strings.TrimSpace(out) != "ls" {
		t.Fatalf("--password-stdin failed: out=%q err=%v", out, err)
	}

	if _, _, err := run("master-pass\n", "--password-stdin", "import", "-"); err == nil {
		t.Fatal("expected --password-stdin with import - to fail")
	}

	if _, _, err := run("master-pass\n", "--password-stdin", "new", "github:me"); err == nil {
		t.Fatal("expected --password-stdin with new (stdin secret) to fail")
	}

	// 6. Restore FOB_PASS and check vault ls alias and vault keychain status --json.
	t.Setenv("FOB_PASS", "master-pass")

	if out, _, err := run("", "vault", "ls"); err != nil ||
		strings.TrimSpace(out) != config.DefaultVault {
		t.Fatalf("vault ls failed: out=%q err=%v", out, err)
	}

	kcOut, _, err := run("", "vault", "keychain", "status", "--json")
	if err != nil {
		t.Fatalf("vault keychain status --json failed: %v", err)
	}

	var kcStatus struct {
		Vault   string `json:"vault"`
		Enabled bool   `json:"enabled"`
	}
	if err := json.Unmarshal([]byte(kcOut), &kcStatus); err != nil {
		t.Fatalf("invalid keychain status JSON: %v\n%s", err, kcOut)
	}

	if kcStatus.Vault != "default" || kcStatus.Enabled {
		t.Fatalf("unexpected keychain status JSON: %+v", kcStatus)
	}

	// 8. Export unencrypted to existing file requires both --yes and --force.
	expPath := filepath.Join(tmp, "out.txt")
	if err := os.WriteFile(expPath, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, _, err := run("", "export", "-F", "otpauth", "--unencrypted", "--force", "-o", expPath); err == nil {
		t.Fatal("expected unencrypted overwrite without --yes to fail")
	}

	if _, _, err := run("", "export", "-F", "otpauth", "--unencrypted", "--yes", "-o", expPath); err == nil {
		t.Fatal("expected unencrypted overwrite without --force to fail")
	}

	if _, errOut, err := run("", "export", "-F", "otpauth", "--unencrypted", "--yes", "--force", "-o", expPath); err != nil ||
		!strings.Contains(errOut, "Exported") {
		t.Fatalf("expected export to succeed with --yes --force: err=%v errOut=%q", err, errOut)
	}

	// 9. import --dry-run --json and --compare --json return structured JSON on stdout.
	dryJSON, _, err := run("", "import", "--dry-run", "--json", expPath)
	if err != nil {
		t.Fatalf("import --dry-run --json failed: %v", err)
	}

	var dryRes struct {
		Validated  int `json:"validated"`
		Duplicates int `json:"duplicates"`
		Skipped    int `json:"skipped"`
	}
	if err := json.Unmarshal([]byte(dryJSON), &dryRes); err != nil || dryRes.Validated != 1 {
		t.Fatalf("unexpected dry-run JSON: err=%v out=%q", err, dryJSON)
	}

	cmpJSON, _, err := run("", "import", "--compare", "--json", expPath)
	if err != nil {
		t.Fatalf("import --compare --json failed: %v", err)
	}

	var cmpRes struct {
		New        int `json:"new"`
		Duplicates int `json:"duplicates"`
		Conflicts  int `json:"conflicts"`
		Skipped    int `json:"skipped"`
	}
	if err := json.Unmarshal([]byte(cmpJSON), &cmpRes); err != nil || cmpRes.Duplicates != 1 {
		t.Fatalf("unexpected compare JSON: err=%v out=%q", err, cmpJSON)
	}

	// 10. import --compare against a vault that does not exist yet reports entries as new.
	missingCmpJSON, _, err := run(
		"",
		"--vault",
		"missing",
		"import",
		"--compare",
		"--json",
		expPath,
	)
	if err != nil {
		t.Fatalf("import --compare (no vault) failed: %v", err)
	}

	var missingCmpRes struct {
		New        int `json:"new"`
		Duplicates int `json:"duplicates"`
	}
	if err := json.Unmarshal([]byte(missingCmpJSON), &missingCmpRes); err != nil ||
		missingCmpRes.New != 1 || missingCmpRes.Duplicates != 0 {
		t.Fatalf("unexpected compare (no vault) JSON: err=%v out=%q", err, missingCmpJSON)
	}

	// A symlink loop forces a stat error even when running as root.
	if runtime.GOOS != testOSWindows {
		cfg, err := config.Load("loop")
		if err != nil {
			t.Fatal(err)
		}

		if err := os.Symlink(cfg.Paths.Vault, cfg.Paths.Vault); err != nil {
			t.Fatal(err)
		}

		out, _, err := run("", "--vault", "loop", "import", "--compare", "--json", expPath)

		pathErr, ok := errors.AsType[*os.PathError](err)
		if !ok || pathErr.Path != cfg.Paths.Vault || out != "" {
			t.Fatalf("expected vault path error and no comparison, got err=%v out=%q", err, out)
		}
	}
}
