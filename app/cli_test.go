package app_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLI_EndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping E2E binary test in short mode")
	}

	tmpDir := t.TempDir()
	binPath := filepath.Join(tmpDir, "fob")

	buildCmd := exec.Command("go", "build", "-ldflags", "-X github.com/ayoisaiah/fob/app.VersionString=v0.1.0-test", "-o", binPath, "../cmd/fob")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build binary: %v\n%s", err, out)
	}

	dataHome := filepath.Join(tmpDir, "data")

	configHome := filepath.Join(tmpDir, "config")
	if err := os.MkdirAll(filepath.Join(dataHome, "fob"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(configHome, 0o700); err != nil {
		t.Fatal(err)
	}

	runFob := func(stdin string, args ...string) (stdout, stderr string, err error) {
		cmd := exec.Command(binPath, args...)

		cmd.Env = append(
			os.Environ(),
			"XDG_DATA_HOME="+dataHome,
			"XDG_CONFIG_HOME="+configHome,
			"FOB_PASS=test-master-password",
		)
		if stdin != "" {
			cmd.Stdin = strings.NewReader(stdin)
		}

		var outBuf, errBuf bytes.Buffer

		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		err = cmd.Run()

		return outBuf.String(), errBuf.String(), err
	}

	// 1. Version output
	out, _, err := runFob("", "--version")
	if err != nil {
		t.Fatalf("--version failed: %v", err)
	}

	if !strings.Contains(out, "v0.1.0-test") {
		t.Errorf("expected version in output, got %q", out)
	}

	// 2. Reject invalid secret during enrollment
	_, errOut, err := runFob("!!!!!INVALID", "new", "bad:user")
	if err == nil {
		t.Fatal("expected non-zero exit for invalid secret")
	}

	if !strings.Contains(errOut, "invalid base32 secret") || strings.Contains(errOut, "INVALID") {
		t.Errorf("unexpected error output: %q", errOut)
	}

	// 3. Enroll two accounts via stdin
	out, _, err = runFob("JBSWY3DPEHPK3PXP\n", "new", "github:work")
	if err != nil {
		t.Fatalf("new github:work failed: %v", err)
	}

	if !strings.Contains(out, "github") || !strings.Contains(out, "work") {
		t.Errorf("unexpected new output: %q", out)
	}

	_, _, err = runFob("GEZDGNBVGY3TQOJQ\n", "new", "github:personal")
	if err != nil {
		t.Fatalf("new github:personal failed: %v", err)
	}

	// 4. List accounts without revealing codes
	out, _, err = runFob("", "ls")
	if err != nil {
		t.Fatalf("ls failed: %v", err)
	}

	if out != "github:personal\ngithub:work\n" {
		t.Errorf("unexpected ls output: %q", out)
	}

	// The same account label can exist independently in two vaults.
	if _, _, err := runFob("JBSWY3DPEHPK3PXP\n", "--vault", "work", "new", "github:work"); err != nil {
		t.Fatal("named enrollment failed", err)
	}
	if out, _, err := runFob("", "vaults"); err != nil || out != "default\nwork\n" {
		t.Fatal("expected default and work vaults")
	}
	if out, _, err := runFob("", "--vault", "Work", "ls"); err != nil || out != "github:work\n" {
		t.Fatal("wrong named vault listing")
	}
	if _, _, err := runFob("", "--vault", "work", "rm", "--force", "github:work"); err != nil {
		t.Fatal("named removal failed")
	}
	if out, _, err := runFob("", "--vault", "default", "ls"); err != nil || out != "github:personal\ngithub:work\n" {
		t.Fatal("named removal affected default vault")
	}
	if _, err := os.Stat(filepath.Join(dataHome, "fob", "vault.enc")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runFob("", "--vault", "../other", "ls"); err == nil {
		t.Fatal("path accepted as vault name")
	}

	// 5. Lookup nonexistent account -> non-zero exit + stderr
	_, errOut, err = runFob("", "nonexistent")
	if err == nil {
		t.Fatal("expected non-zero exit for nonexistent account")
	}

	if !strings.Contains(errOut, "no matching authenticator") {
		t.Errorf("expected error on stderr, got %q", errOut)
	}

	// 6. Ambiguous --raw must fail
	_, errOut, err = runFob("", "--raw", "github")
	if err == nil {
		t.Fatal("expected error for ambiguous --raw")
	}

	if !strings.Contains(errOut, "ambiguous match") {
		t.Errorf("expected ambiguous match error, got %q", errOut)
	}

	// 7. Unambiguous --raw prints 6 digits only
	out, _, err = runFob("", "--raw", "github:work")
	if err != nil {
		t.Fatalf("--raw github:work failed: %v", err)
	}

	code := strings.TrimSpace(out)
	if len(code) != 6 {
		t.Errorf("expected 6-digit raw code, got %q", code)
	}

	// 8. Remove with --force
	out, _, err = runFob("", "rm", "--force", "github:work")
	if err != nil {
		t.Fatalf("rm failed: %v", err)
	}

	if !strings.Contains(out, "github:work") {
		t.Errorf("unexpected rm output: %q", out)
	}

	// 9. Verify only github:personal remains
	out, _, err = runFob("", "ls")
	if err != nil {
		t.Fatalf("ls after rm failed: %v", err)
	}

	if out != "github:personal\n" {
		t.Errorf("unexpected ls output after rm: %q", out)
	}

	const backup = "otpauth://totp/Example:work?secret=JBSWY3DPEHPK3PXP&algorithm=SHA256&digits=8&period=60\r\notpauth://hotp/Other?secret=ABC\n"

	file := filepath.Join(tmpDir, "backup.txt")
	if err := os.WriteFile(file, []byte(backup), 0o600); err != nil {
		t.Fatal(err)
	}

	out, errOut, err = runFob("", "import", "--dry-run", file)
	if err != nil || !strings.Contains(out, "Validated 1 TOTP accounts, skipped 1") {
		t.Fatalf("preview: %s %s %v", out, errOut, err)
	}

	out, errOut, err = runFob(backup, "import", "-")
	if err != nil || !strings.Contains(out, "Imported 1") {
		t.Fatalf("import: %s %s %v", out, errOut, err)
	}

	out, _, err = runFob("", "--raw", "Example:work")
	if err != nil || len(strings.TrimSpace(out)) != 8 {
		t.Fatalf("imported account: %s %v", out, err)
	}

	_, _, err = runFob("otpauth://totp/First?secret=MZXW6YTB\n"+backup, "import", "-")
	if err == nil {
		t.Fatal("expected conflict")
	}

	out, _, err = runFob("", "ls")
	if err != nil || out != "Example:work\ngithub:personal\n" {
		t.Fatalf("partial import: %s %v", out, err)
	}
}
