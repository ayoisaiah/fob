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
	"github.com/ayoisaiah/fob/internal/vault"
)

const testOSWindows = "windows"

func runContractCLI(t *testing.T, stdin string, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	var outBuf, errBuf bytes.Buffer

	origStdin := os.Stdin

	if stdin != "" {
		r, w, pipeErr := os.Pipe()
		if pipeErr != nil {
			t.Fatal(pipeErr)
		}

		if _, err := w.WriteString(stdin); err != nil {
			t.Fatal(err)
		}

		if err := w.Close(); err != nil {
			t.Fatal(err)
		}

		os.Stdin = r

		defer func() {
			os.Stdin = origStdin

			if err := r.Close(); err != nil {
				t.Error(err)
			}
		}()
	}

	cliApp := app.CreateCLIApp(strings.NewReader(stdin), &outBuf, &errBuf)
	err = cliApp.Run(t.Context(), append([]string{config.AppName}, args...))

	return outBuf.String(), errBuf.String(), err
}

func TestCLIContract(t *testing.T) {
	tmp := t.TempDir()
	t.Cleanup(xdg.Reload)
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	t.Setenv("NO_COLOR", "1")
	t.Setenv("FOB_PASS", "master-pass")
	xdg.Reload()

	const secret = "JBSWY3DPEHPK3PXP"

	t.Run("reject secret argument", func(t *testing.T) {
		if _, _, err := runContractCLI(t, "", "new", "github:work", secret); err == nil {
			t.Fatal("expected secret as argument to fail")
		} else {
			if strings.Contains(err.Error(), secret) {
				t.Fatal("error leaked secret")
			}

			if got := apperr.ExitCodeOf(err); got != 7 {
				t.Fatalf("secret-as-arg exit code = %d, want 7 (err=%v)", got, err)
			}
		}
	})

	t.Run("missing vault", func(t *testing.T) {
		if _, _, err := runContractCLI(t, "", "code", "ls"); apperr.ExitCodeOf(err) != 6 {
			t.Fatalf("no-vault exit code = %d, want 6 (err=%v)", apperr.ExitCodeOf(err), err)
		}

		if out, _, err := runContractCLI(t, "", "ls", "--json"); err != nil ||
			strings.TrimSpace(out) != "[]" {
			t.Fatalf("no-vault ls --json = (%q, %v), want (\"[]\", nil)", out, err)
		}
	})

	t.Run("usage errors", func(t *testing.T) {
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
			{cmdTypo},

			{cmdVault, cmdTypo},
			{cmdConfig, cmdTypo},
			{cmdVault, "keychain", cmdTypo},
		} {
			if _, _, err := runContractCLI(t, "", args...); apperr.ExitCodeOf(err) != 7 {
				t.Fatalf("%v exit code = %d, want 7 (err=%v)", args, apperr.ExitCodeOf(err), err)
			}
		}
	})

	if _, _, err := runContractCLI(t, secret+"\n", "new", "ls"); err != nil {
		t.Fatalf("enroll ls failed: %v", err)
	}

	t.Run("code for account named ls", func(t *testing.T) {
		out, _, err := runContractCLI(t, "", "code", "ls", "--raw")
		if err != nil || len(strings.TrimSpace(out)) != 6 {
			t.Fatalf("fob code ls --raw: out=%q err=%v", out, err)
		}
	})

	t.Run("wrong password", func(t *testing.T) {
		t.Setenv("FOB_PASS", "wrong-pass")

		if _, _, err := runContractCLI(t, "", "ls"); !errors.Is(err, vault.ErrUnlockFailed) {
			t.Fatalf("wrong password err = %v, want vault.ErrUnlockFailed", err)
		}
	})

	t.Run("password file", func(t *testing.T) {
		t.Setenv("FOB_PASS", "")

		pwFile := filepath.Join(tmp, "pass.txt")
		if err := os.WriteFile(pwFile, []byte("master-pass\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		if out, _, err := runContractCLI(t, "", "--password-file", pwFile, "ls"); err != nil ||
			strings.TrimSpace(out) != "ls" {
			t.Fatalf("--password-file 0600 failed: out=%q err=%v", out, err)
		}

		if runtime.GOOS != testOSWindows {
			if err := os.Chmod(pwFile, 0o644); err != nil {
				t.Fatal(err)
			}

			if _, _, err := runContractCLI(t, "", "--password-file", pwFile, "ls"); err == nil ||
				!strings.Contains(err.Error(), "0600") {
				t.Fatalf("expected insecure permission error for 0644, got %v", err)
			}
		}
	})

	t.Run("password stdin", func(t *testing.T) {
		t.Setenv("FOB_PASS", "")

		if out, _, err := runContractCLI(t, "master-pass\n", "--password-stdin", "ls"); err != nil ||
			strings.TrimSpace(out) != "ls" {
			t.Fatalf("--password-stdin failed: out=%q err=%v", out, err)
		}

		if _, _, err := runContractCLI(t, "master-pass\n", "--password-stdin", "import", "-"); err == nil {
			t.Fatal("expected --password-stdin with import - to fail")
		}

		if _, _, err := runContractCLI(t, "master-pass\n", "--password-stdin", "new", "github:me"); err == nil {
			t.Fatal("expected --password-stdin with new (stdin secret) to fail")
		}
	})

	t.Run("vault status", func(t *testing.T) {
		if out, _, err := runContractCLI(t, "", "vault", "ls"); err != nil ||
			strings.TrimSpace(out) != config.DefaultVault {
			t.Fatalf("vault ls failed: out=%q err=%v", out, err)
		}

		kcOut, _, err := runContractCLI(t, "", "vault", "keychain", "status", "--json")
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
	})

	t.Run("unencrypted overwrite", func(t *testing.T) {
		expPath := filepath.Join(tmp, "out.txt")
		if err := os.WriteFile(expPath, []byte("existing"), 0o600); err != nil {
			t.Fatal(err)
		}

		if _, _, err := runContractCLI(t, "", "export", "-F", "otpauth", "--unencrypted", "--force", "-o", expPath); err == nil {
			t.Fatal("expected unencrypted overwrite without --yes to fail")
		}

		if _, _, err := runContractCLI(t, "", "export", "-F", "otpauth", "--unencrypted", "--yes", "-o", expPath); err == nil {
			t.Fatal("expected unencrypted overwrite without --force to fail")
		}

		if _, errOut, err := runContractCLI(t, "", "export", "-F", "otpauth", "--unencrypted", "--yes", "--force", "-o", expPath); err != nil ||
			!strings.Contains(errOut, "Exported") {
			t.Fatalf("expected export to succeed with --yes --force: err=%v errOut=%q", err, errOut)
		}
	})

	input := filepath.Join(tmp, "accounts.txt")
	if err := os.WriteFile(input, []byte("otpauth://totp/ls?secret="+secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		vault                string
		newCount, duplicates int
	}{
		{config.DefaultVault, 0, 1},
		{"missing", 1, 0},
	} {
		t.Run("import dry run/"+tc.vault, func(t *testing.T) {
			out, _, err := runContractCLI(
				t,
				"",
				"--vault",
				tc.vault,
				"import",
				"--dry-run",
				"--json",
				input,
			)
			if err != nil {
				t.Fatal(err)
			}

			var result struct {
				New        int `json:"new"`
				Duplicates int `json:"duplicates"`
			}
			if err := json.Unmarshal([]byte(out), &result); err != nil {
				t.Fatal(err)
			}

			if result.New != tc.newCount || result.Duplicates != tc.duplicates {
				t.Fatalf("got %+v, want new=%d duplicates=%d", result, tc.newCount, tc.duplicates)
			}
		})
	}

	t.Run("import dry run/vault path error", func(t *testing.T) {
		// A symlink loop forces a stat error even when running as root.
		if runtime.GOOS != testOSWindows {
			cfg, err := config.Load("loop")
			if err != nil {
				t.Fatal(err)
			}

			if err := os.Symlink(cfg.Paths.Vault, cfg.Paths.Vault); err != nil {
				t.Fatal(err)
			}

			out, _, err := runContractCLI(
				t,
				"",
				"--vault",
				"loop",
				"import",
				"--dry-run",
				"--json",
				input,
			)

			pathErr, ok := errors.AsType[*os.PathError](err)
			if !ok || pathErr.Path != cfg.Paths.Vault || out != "" {
				t.Fatalf("expected vault path error and no comparison, got err=%v out=%q", err, out)
			}
		}
	})
}
