package app_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adrg/xdg"

	"github.com/ayoisaiah/fob/app"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/vault"
)

func TestMoveBetweenVaultsAndSelectiveExport(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", tmpDir)
	t.Setenv("XDG_CONFIG_HOME", tmpDir)
	xdg.Reload()
	t.Cleanup(xdg.Reload)
	t.Setenv("FOB_PASS", "test-pass")
	t.Setenv("FOB_BACKUP_PASS", "backup-pass")

	runFobWithStdin := func(stdin string, args ...string) (string, error) {
		t.Helper()

		var outBuf, errBuf bytes.Buffer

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

		cliApp := app.CreateCLIApp(strings.NewReader(stdin), &outBuf, &errBuf)
		err := cliApp.Run(t.Context(), append([]string{"fob"}, args...))

		return errBuf.String(), err
	}

	runFob := func(args ...string) (string, error) {
		t.Helper()
		return runFobWithStdin("", args...)
	}

	// Seed default vault with three accounts.
	if _, err := runFobWithStdin("JBSWY3DPEHPK3PXP\n", "new", "--algo", "SHA256", "--digits", "8", "--period", "60", "github:work"); err != nil {
		t.Fatalf("seed github:work failed: %v", err)
	}

	if _, err := runFobWithStdin("GEZDGNBVGY3TQOJQ\n", "new", "github:personal"); err != nil {
		t.Fatalf("seed github:personal failed: %v", err)
	}

	if _, err := runFobWithStdin("MZXW6YTBOI======\n", "new", "gitlab:ops"); err != nil {
		t.Fatalf("seed gitlab:ops failed: %v", err)
	}

	// Reject moving to the same vault.
	if _, err := runFob("mv", "github:work", "--to-vault", "default"); err == nil {
		t.Fatal("expected same-vault move to fail")
	}

	// Selective export of a single exact account.
	singleOut := filepath.Join(tmpDir, "github.json")
	if errOut, err := runFob("export", "--format", "aegis", "--unencrypted", "--yes", "--output", singleOut, "github:work"); err != nil {
		t.Fatalf("single export failed: err=%v errOut=%q", err, errOut)
	}

	singleData, err := os.ReadFile(singleOut)
	if err != nil {
		t.Fatalf("read single export: %v", err)
	}

	if got := strings.Count(string(singleData), `"secret"`); got != 1 ||
		!strings.Contains(string(singleData), `"issuer": "github"`) ||
		!strings.Contains(string(singleData), `"name": "work"`) {
		t.Fatalf("unexpected single export contents:\n%s", singleData)
	}

	// Selective export of multiple issuers with deduplication (github matches both, github:work deduplicated).
	devOut := filepath.Join(tmpDir, "dev.json")
	if errOut, err := runFob("export", "--format", "aegis", "--unencrypted", "--yes", "--output", devOut, "github", "gitlab", "github:work"); err != nil {
		t.Fatalf("multi export failed: err=%v errOut=%q", err, errOut)
	}

	devData, err := os.ReadFile(devOut)
	if err != nil {
		t.Fatalf("read multi export: %v", err)
	}

	if got := strings.Count(string(devData), `"secret"`); got != 3 {
		t.Fatalf("expected 3 deduplicated entries in multi export, got %d:\n%s", got, devData)
	}

	// Non-matching selective export returns exit code 2.
	if _, err := runFob("export", "--format", "otpauth", "--yes", "missing"); err == nil {
		t.Fatal("expected missing selective export to fail")
	}

	// Interactive import without a TTY fails cleanly.
	if _, err := runFob("import", "--interactive", devOut); err == nil ||
		!strings.Contains(err.Error(), "requires a terminal") {
		t.Fatalf("expected interactive import TTY error, got %v", err)
	}

	// --compare implies --dry-run and opens the vault read-only without modifying it.
	if errOut, err := runFob("import", "--compare", devOut); err != nil {
		t.Fatalf("import --compare failed: err=%v errOut=%q", err, errOut)
	}

	// --dry-run --compare opens the vault read-only without modifying it.
	if errOut, err := runFob("import", "--dry-run", "--compare", devOut); err != nil {
		t.Fatalf("import --dry-run --compare failed: err=%v errOut=%q", err, errOut)
	}

	// mv --to-vault without an account defaults to interactive selection.
	if _, err := runFob("mv", "--to-vault", "work"); err == nil ||
		!strings.Contains(err.Error(), "requires a terminal") {
		t.Fatalf("expected mv interactive TTY error, got %v", err)
	}

	// Move github:work to a new 'work' vault, preserving metadata.
	if errOut, err := runFob("mv", "github:work", "--to-vault", "work"); err != nil {
		t.Fatalf("mv --to-vault work failed: err=%v errOut=%q", err, errOut)
	}

	openVaultForTest := func(name string) *vault.Vault {
		t.Helper()

		cfg, err := config.Load(name)
		if err != nil {
			t.Fatalf("load config %s: %v", name, err)
		}

		v, err := vault.OpenExisting(cfg.Paths.Vault, "test-pass")
		if err != nil {
			t.Fatalf("open vault %s: %v", name, err)
		}

		t.Cleanup(v.Lock)

		return v
	}

	// Verify source no longer has github:work and destination has it with metadata preserved.
	if _, ok := openVaultForTest("default").Get("github:work"); ok {
		t.Fatal("expected github:work removed from default vault")
	}

	moved, ok := openVaultForTest("work").Get("github:work")
	if !ok {
		t.Fatal("expected github:work in work vault")
	}

	if moved.Algorithm != "SHA256" || moved.Digits != 8 || moved.Period != 60 {
		t.Fatalf("expected metadata preserved in work vault, got %+v", moved)
	}

	// Destination conflict must reject the move and keep the source intact.
	if _, err := runFobWithStdin("JBSWY3DPEHPK3PXP\n", "new", "github:work"); err != nil {
		t.Fatalf("re-seed conflict failed: %v", err)
	}

	if _, err := runFob("mv", "github:work", "--to-vault", "work"); err == nil {
		t.Fatal("expected destination conflict to fail")
	}

	if _, ok := openVaultForTest("default").Get("github:work"); !ok {
		t.Fatal("expected source intact after destination conflict")
	}

	// Move from 'work' to 'personal' vault.
	if errOut, err := runFob("--vault", "work", "mv", "github:work", "--to-vault", "personal"); err != nil {
		t.Fatalf("mv work -> personal failed: err=%v errOut=%q", err, errOut)
	}

	if _, ok := openVaultForTest("work").Get("github:work"); ok {
		t.Fatal("expected github:work removed from work vault")
	}

	if _, ok := openVaultForTest("personal").Get("github:work"); !ok {
		t.Fatal("expected github:work in personal vault")
	}
}
