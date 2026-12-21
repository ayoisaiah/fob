package app_test

import (
	"bytes"
	"encoding/base32"
	"encoding/json/v2"
	"errors"
	"fmt"
	"image/jpeg"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/adrg/xdg"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"

	"github.com/ayoisaiah/fob/app"
	bak "github.com/ayoisaiah/fob/internal/backup"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/vault"
)

func TestMain(m *testing.M) {
	// Commands and key bindings capture translations during package initialization.
	if os.Getenv("LC_ALL") == "en_US.UTF-8" {
		os.Exit(m.Run())
	}

	cmd := exec.Command(os.Args[0], os.Args[1:]...)

	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")

	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			os.Exit(exit.ExitCode())
		}

		log.Fatal(err)
	}
}

func TestCLI_EndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping E2E binary test in short mode")
	}

	tmpDir := t.TempDir()

	binPath := filepath.Join(tmpDir, "fob")
	if runtime.GOOS == testOSWindows {
		binPath += ".exe"
	}

	buildCmd := exec.Command(
		"go",
		"build",
		"-ldflags",
		"-X github.com/ayoisaiah/fob/app.VersionString=v0.1.0-test",
		"-o",
		binPath,
		"../cmd/fob",
	)
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to build binary: %v\n%s", err, out)
	}

	dataHome := filepath.Join(tmpDir, "data")

	configHome := filepath.Join(tmpDir, "config")

	if err := os.MkdirAll(dataHome, 0o700); err != nil {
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
	_, errOut, err = runFob("JBSWY3DPEHPK3PXP\n", "new", "github:work")
	if err != nil {
		t.Fatalf("new github:work failed: %v", err)
	}

	if !strings.Contains(errOut, "github") || !strings.Contains(errOut, "work") {
		t.Errorf("unexpected new output: %q", errOut)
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

	// 4b. List accounts as JSON without leaking secrets
	out, _, err = runFob("", "ls", "--json")
	if err != nil {
		t.Fatalf("ls --json failed: %v", err)
	}

	if strings.Contains(out, "JBSWY3DPEHPK3PXP") || strings.Contains(out, "GEZDGNBVGY3TQOJQ") ||
		strings.Contains(out, `"secret"`) {
		t.Fatalf("ls --json leaked secret material: %s", out)
	}

	var listJSON []struct {
		Label     string `json:"label"`
		Issuer    string `json:"issuer"`
		Account   string `json:"account"`
		Algorithm string `json:"algorithm"`
		Digits    int    `json:"digits"`
		Period    int    `json:"period"`
		Pinned    bool   `json:"pinned"`
	}
	if err := json.Unmarshal([]byte(out), &listJSON); err != nil {
		t.Fatalf("invalid ls --json output: %v\n%s", err, out)
	}

	if len(listJSON) != 2 || listJSON[0].Label != "github:personal" ||
		listJSON[1].Label != "github:work" || listJSON[0].Algorithm != "SHA1" ||
		listJSON[0].Digits != 6 || listJSON[0].Period != 30 {
		t.Fatalf("unexpected ls --json entries: %+v", listJSON)
	}

	// The same account label can exist independently in two vaults.
	if _, _, err := runFob("JBSWY3DPEHPK3PXP\n", "--vault", "work", "new", "github:work"); err != nil {
		t.Fatal("named enrollment failed", err)
	}

	if out, _, err := runFob("", "vault", "list"); err != nil || out != "default\nwork\n" {
		t.Fatal("expected default and work vaults")
	}

	out, _, err = runFob("", "vault", "list", "--json")
	if err != nil {
		t.Fatalf("vault list --json failed: %v", err)
	}

	var vaultsJSON []string
	if err := json.Unmarshal([]byte(out), &vaultsJSON); err != nil {
		t.Fatalf("invalid vault list --json output: %v\n%s", err, out)
	}

	if len(vaultsJSON) != 2 || vaultsJSON[0] != "default" || vaultsJSON[1] != "work" {
		t.Fatalf("unexpected vault list --json output: %+v", vaultsJSON)
	}

	if out, _, err := runFob("", "--vault", "Work", "ls"); err != nil || out != "github:work\n" {
		t.Fatal("wrong named vault listing")
	}

	if _, _, err := runFob("", "--vault", "work", "rm", "--yes", "github:work"); err != nil {
		t.Fatal("named removal failed")
	}

	// Empty vault should return [] for ls --json
	out, _, err = runFob("", "--vault", "work", "ls", "--json")
	if err != nil || strings.TrimSpace(out) != "[]" {
		t.Fatalf("expected empty JSON array for empty vault, got err=%v out=%q", err, out)
	}

	if out, _, err := runFob("", "--vault", "default", "ls"); err != nil ||
		out != "github:personal\ngithub:work\n" {
		t.Fatal("named removal affected default vault")
	}

	if _, err := os.Stat(filepath.Join(dataHome, "fob", "vault.enc")); err != nil {
		t.Fatal(err)
	}

	if _, _, err := runFob("", "--vault", "../other", "ls"); err == nil {
		t.Fatal("path accepted as vault name")
	}

	// 5. Lookup nonexistent account -> non-zero exit + stderr
	_, errOut, err = runFob("", "code", "nonexistent")
	if err == nil {
		t.Fatal("expected non-zero exit for nonexistent account")
	}

	if !strings.Contains(errOut, "no matching authenticator") {
		t.Errorf("expected error on stderr, got %q", errOut)
	}

	// 6. Ambiguous --raw must fail
	_, errOut, err = runFob("", "code", "--raw", "github")
	if err == nil {
		t.Fatal("expected error for ambiguous --raw")
	}

	if !strings.Contains(errOut, "ambiguous match") {
		t.Errorf("expected ambiguous match error, got %q", errOut)
	}

	// 7. Unambiguous --raw prints 6 digits only
	out, _, err = runFob("", "code", "--raw", "github:work")
	if err != nil {
		t.Fatalf("code --raw github:work failed: %v", err)
	}

	code := strings.TrimSpace(out)
	if len(code) != 6 {
		t.Errorf("expected 6-digit raw code, got %q", code)
	}

	// 8. Remove with --yes
	_, errOut, err = runFob("", "rm", "--yes", "github:work")
	if err != nil {
		t.Fatalf("rm failed: %v", err)
	}

	if !strings.Contains(errOut, "github:work") {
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

	const backup = "otpauth://totp/Example:work?secret=JBSWY3DPEHPK3PXP&algorithm=SHA256&digits=8&period=30\r\notpauth://bogus/Other?secret=ABC\n"

	file := filepath.Join(tmpDir, "backup.txt")
	if err := os.WriteFile(file, []byte(backup), 0o600); err != nil {
		t.Fatal(err)
	}

	out, errOut, err = runFob("", "import", "--dry-run", file)
	if err != nil || !strings.Contains(errOut, "Validated 1 TOTP accounts, skipped 1") {
		t.Fatalf("preview: %s %s %v", out, errOut, err)
	}

	out, errOut, err = runFob(backup, "import", "-")
	if err != nil || !strings.Contains(errOut, "Imported 1") {
		t.Fatalf("import: %s %s %v", out, errOut, err)
	}

	out, _, err = runFob("", "code", "--raw", "Example:work")
	if err != nil || len(strings.TrimSpace(out)) != 8 {
		t.Fatalf("imported account: %s %v", out, err)
	}

	_, _, err = runFob("otpauth://totp/First?secret=MZXW6YTB\n"+backup, "import", "-")
	if err == nil {
		t.Fatal("expected conflict")
	}

	const wantAccounts = "Example:work\ngithub:personal\n"

	out, _, err = runFob("", "ls")
	if err != nil || out != wantAccounts {
		t.Fatalf("partial import: %s %v", out, err)
	}

	for _, params := range []string{`"Digits":0,"Period":30`, `"Digits":6,"Period":0`} {
		malformed := `{"Authenticators":[{"Type":2,"Issuer":"Bad","Secret":"MZXW6YTB",` + params + `}]}`
		for _, args := range [][]string{{"import", "--dry-run", "-"}, {"import", "-"}} {
			if _, _, err := runFob(malformed, args...); err == nil {
				t.Fatalf("%v accepted %s", args, params)
			}
		}
	}

	// 10. Unencrypted export refuses non-interactive plaintext without --yes
	_, errOut, err = runFob("", "export", "--unencrypted")
	if err == nil || !strings.Contains(errOut, "--yes") {
		t.Fatalf("expected non-interactive export refusal, got err=%v stderr=%q", err, errOut)
	}

	defaultExport, errOut, err := runFob("", "export", "--unencrypted", "--yes")
	if err != nil || !strings.Contains(defaultExport, `"version": 1`) ||
		!strings.Contains(defaultExport, `"items"`) {
		t.Fatalf(
			"default export format mismatch: err=%v out=%q errOut=%q",
			err,
			defaultExport,
			errOut,
		)
	}

	vaultDir := filepath.Join(dataHome, "fob")

	alias := filepath.Join(tmpDir, "vaults")
	if err := os.Symlink(vaultDir, alias); err != nil {
		t.Fatal(err)
	}

	linked := filepath.Join(tmpDir, "linked.json")
	if err := os.Link(filepath.Join(vaultDir, "vault.enc"), linked); err != nil {
		t.Fatal(err)
	}

	const force = "--force"

	for _, tc := range []struct{ path, flag string }{
		{linked, force},
		{filepath.Join(vaultDir, "vault-work.enc"), force},
		{filepath.Join(alias, "vault.enc"), "--yes"},
		{filepath.Join(vaultDir, "vault.enc"), force},
	} {
		before, err := os.ReadFile(tc.path)
		if err != nil {
			t.Fatal(err)
		}

		stdout, stderr, err := runFob("", "export", "--format", "fob", "--output", tc.path, tc.flag)
		if err == nil || stdout != "" || !strings.Contains(stderr, "vault file") {
			t.Errorf("expected vault export refusal for %s with %s", tc.path, tc.flag)
		}

		if after, err := os.ReadFile(tc.path); err != nil || !bytes.Equal(before, after) {
			t.Fatalf("export changed vault %s", tc.path)
		}
	}

	exportDir := exportTestDir(t)

	existing := filepath.Join(exportDir, "vault.enc")
	if err := os.WriteFile(existing, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, errOut, err = runFob(
		"",
		"export",
		"--format",
		"fob",
		"--unencrypted",
		"--output",
		existing,
		"--yes",
	)
	if err == nil || !strings.Contains(errOut, force) {
		t.Fatalf("expected overwrite refusal: %v %s", err, errOut)
	}

	if data, err := os.ReadFile(existing); err != nil || string(data) != "original" {
		t.Fatal("refused overwrite changed destination")
	}

	if _, stderr, err := runFob("", "export", "--format", "fob", "--unencrypted", "--output", existing, "--yes", force); err != nil {
		t.Fatalf("forced overwrite: %v %s", err, stderr)
	}

	assertPrivateExport(t, existing)

	// 11. Export to file and stdout across formats, then re-import into a fresh vault
	for _, fmtName := range []string{"otpauth", "stratum", string(bak.FormatAegis), "2fas", "google", "bitwarden", "ente", "freeotp", "andotp", "keepassxc", string(bak.FormatFob)} {
		exportFile := filepath.Join(exportDir, "export-"+fmtName+".bak")

		out, errOut, err = runFob(
			"",
			"export",
			"--format",
			fmtName,
			"--unencrypted",
			"--yes",
			"--output",
			exportFile,
		)
		if err != nil || !strings.Contains(errOut, "Exported 2 TOTP accounts") {
			t.Fatalf("export %s to file failed: %v out=%q err=%q", fmtName, err, out, errOut)
		}

		assertPrivateExport(t, exportFile)

		vaultName := "restore-" + fmtName

		out, errOut, err = runFob(
			"",
			"--vault",
			vaultName,
			"import",
			"--format",
			fmtName,
			exportFile,
		)
		if err != nil || !strings.Contains(errOut, "Imported 2 TOTP accounts") {
			t.Fatalf(
				"import %s into %s failed: %v out=%q err=%q",
				fmtName,
				vaultName,
				err,
				out,
				errOut,
			)
		}

		out, _, err = runFob("", "--vault", vaultName, "ls")
		if err != nil || out != wantAccounts {
			t.Fatalf("restored vault %s ls mismatch: %q %v", vaultName, out, err)
		}
	}

	// 12. Export to stdout and re-import with --skip-duplicates
	exported, errOut, err := runFob(
		"",
		"export",
		"--format",
		string(bak.FormatAegis),
		"--unencrypted",
		"--yes",
	)
	if err != nil {
		t.Fatalf("export to stdout failed: %v %s", err, errOut)
	}

	out, errOut, err = runFob(exported, "import", "--skip-duplicates", "-")
	if err != nil || !strings.Contains(errOut, "Imported 0 TOTP accounts, skipped 2 duplicates") {
		t.Fatalf("import --skip-duplicates failed: %v out=%q err=%q", err, out, errOut)
	}

	// 12b. Default encrypted export and import (fob and aegis)
	t.Setenv("FOB_BACKUP_PASS", "backup-pass")

	for _, tc := range []struct {
		format    string
		ext       string
		extraArgs []string
	}{
		{format: string(bak.FormatFob), ext: ".json"},
		{format: bak.FormatAndOTP, ext: ".bin", extraArgs: []string{"--format", bak.FormatAndOTP}},
		{format: string(bak.FormatAegis), ext: ".json", extraArgs: []string{"--format", string(bak.FormatAegis)}},
	} {
		encExportFile := filepath.Join(exportDir, "export-"+tc.format+"-enc"+tc.ext)

		args := append([]string{"export"}, tc.extraArgs...)
		args = append(args, "--output", encExportFile)

		out, errOut, err = runFob("", args...)
		if err != nil || !strings.Contains(errOut, "Exported 2 TOTP accounts") {
			t.Fatalf("encrypted %s export failed: %v out=%q err=%q", tc.format, err, out, errOut)
		}

		assertPrivateExport(t, encExportFile)

		encBytes, err := os.ReadFile(encExportFile)
		if err != nil {
			t.Fatal(err)
		}

		if bytes.Contains(encBytes, []byte("JBSWY3DPEHPK3PXP")) {
			t.Fatalf("encrypted %s export leaked plaintext secret", tc.format)
		}

		restoreVault := "restore-" + tc.format + "-enc"

		out, errOut, err = runFob("", "--vault", restoreVault, "import", encExportFile)
		if err != nil || !strings.Contains(errOut, "Imported 2 TOTP accounts") {
			t.Fatalf("encrypted %s import failed: %v out=%q err=%q", tc.format, err, out, errOut)
		}

		out, _, err = runFob("", "--vault", restoreVault, "ls")
		if err != nil || out != wantAccounts {
			t.Fatalf("restored encrypted %s vault ls mismatch: %q %v", tc.format, out, err)
		}
	}

	t.Setenv("FOB_BACKUP_PASS", "wrong-pass")

	if _, _, err := runFob("", "import", "--dry-run", filepath.Join(exportDir, "export-fob-enc.json")); err == nil {
		t.Fatal("expected encrypted fob import to fail with wrong password")
	}

	if _, _, err := runFob("", "import", "--dry-run", filepath.Join(exportDir, "export-aegis-enc.json")); err == nil {
		t.Fatal("expected encrypted aegis import to fail with wrong password")
	}

	// 13. Rename account without re-enrollment
	beforeExport, errOut, err := runFob("", "export", "--format", "otpauth", "--yes")
	if err != nil {
		t.Fatalf("export before rename failed: %v %s", err, errOut)
	}

	out, errOut, err = runFob("", "mv", "github:personal", "gitlab:oss")
	if err != nil || !strings.Contains(errOut, "github:personal") ||
		!strings.Contains(errOut, "gitlab:oss") {
		t.Fatalf("mv failed: %v out=%q err=%q", err, out, errOut)
	}

	afterExport, errOut, err := runFob("", "export", "--format", "otpauth", "--yes")
	if err != nil {
		t.Fatalf("export after rename failed: %v %s", err, errOut)
	}

	wantExport := strings.Replace(
		strings.Replace(beforeExport, "github:personal", "gitlab:oss", 1),
		"issuer=github",
		"issuer=gitlab",
		1,
	)
	if afterExport != wantExport {
		t.Fatalf("rename altered account parameters:\ngot:\n%s\nwant:\n%s", afterExport, wantExport)
	}

	codeAfter, _, err := runFob("", "code", "--raw", "gitlab:oss")
	if err != nil || len(strings.TrimSpace(codeAfter)) != 6 {
		t.Fatalf("raw code after rename failed: err=%v code=%q", err, codeAfter)
	}

	// Reject renaming onto an existing account
	_, errOut, err = runFob("", "rename", "gitlab:oss", "Example:work")
	if err == nil || !strings.Contains(errOut, "already exists") {
		t.Fatalf("expected duplicate error on rename, err=%v errOut=%q", err, errOut)
	}

	// 14. Change vault password
	runFobWithEnv := func(pass, newPass string, args ...string) (stdout, stderr string, err error) {
		cmd := exec.Command(binPath, args...)

		env := append(
			os.Environ(),
			"XDG_DATA_HOME="+dataHome,
			"XDG_CONFIG_HOME="+configHome,
			"FOB_PASS="+pass,
		)
		if newPass != "" {
			env = append(env, "FOB_NEW_PASS="+newPass)
		}

		cmd.Env = env

		var outBuf, errBuf bytes.Buffer

		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		err = cmd.Run()

		return outBuf.String(), errBuf.String(), err
	}

	// Reject positional arguments to vault passwd
	_, errOut, err = runFobWithEnv(
		"test-master-password",
		"rotated-master-password",
		"vault",
		"passwd",
		"work",
	)
	if err == nil || !strings.Contains(errOut, "--vault") {
		t.Fatalf("expected vault passwd to reject positional args, err=%v errOut=%q", err, errOut)
	}

	out, errOut, err = runFobWithEnv(
		"test-master-password",
		"rotated-master-password",
		"vault",
		"passwd",
	)
	if err != nil || !strings.Contains(errOut, "password for vault default") {
		t.Fatalf("vault passwd failed: %v out=%q err=%q", err, out, errOut)
	}

	// Old password must fail
	if _, _, err := runFobWithEnv("test-master-password", "", "ls"); err == nil {
		t.Fatal("expected old password to fail after passwd")
	}

	// New password must succeed and preserve renamed accounts
	out, errOut, err = runFobWithEnv("rotated-master-password", "", "ls")
	if err != nil || out != "Example:work\ngitlab:oss\n" {
		t.Fatalf("ls with new password failed: %v out=%q err=%q", err, out, errOut)
	}

	// 15. Display terminal QR code for an account (refuse non-TTY unless --force)
	out, errOut, err = runFobWithEnv("rotated-master-password", "", "qr", "gitlab:oss")
	if err == nil || !strings.Contains(errOut, "non-terminal") || out != "" {
		t.Fatalf(
			"expected non-TTY qr command to fail without output: err=%v out=%q errOut=%q",
			err,
			out,
			errOut,
		)
	}

	out, errOut, err = runFobWithEnv("rotated-master-password", "", "qr", "--force", "gitlab:oss")
	if err != nil || !strings.Contains(out, "gitlab:oss") || !strings.ContainsAny(out, "█▀▄") {
		t.Fatalf("qr --force command failed: err=%v out=%q errOut=%q", err, out, errOut)
	}

	// 16. Import QR code images (PNG, JPEG) and Google migration batches
	writeQR := func(path, content string, asJPEG bool) {
		t.Helper()

		matrix, err := qrcode.NewQRCodeWriter().
			Encode(content, gozxing.BarcodeFormat_QR_CODE, 256, 256, nil)
		if err != nil {
			t.Fatal(err)
		}

		var buf bytes.Buffer
		if asJPEG {
			err = jpeg.Encode(&buf, matrix, &jpeg.Options{Quality: 95})
		} else {
			err = png.Encode(&buf, matrix)
		}

		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	qrPNG := filepath.Join(tmpDir, "enroll.png")
	writeQR(qrPNG, "otpauth://totp/QRApp:alice?secret=JBSWY3DPEHPK3PXP&issuer=QRApp", false)

	qrJPG := filepath.Join(tmpDir, "enroll.jpg")
	writeQR(qrJPG, "otpauth://totp/QRJpeg:bob?secret=GEZDGNBVGY3TQOJQ&issuer=QRJpeg", true)

	out, errOut, err = runFob("", "--vault", "qrtest", "new", "--yes", qrPNG)
	if err != nil || !strings.Contains(errOut, "QRApp") {
		t.Fatalf("fob new qr.png failed: err=%v out=%q errOut=%q", err, out, errOut)
	}

	out, errOut, err = runFob("", "--vault", "qrtest", "new", "--yes", qrJPG)
	if err != nil || !strings.Contains(errOut, "QRJpeg") {
		t.Fatalf("fob new qr.jpg failed: err=%v out=%q errOut=%q", err, out, errOut)
	}

	// Export as Google migration URI (single part) and re-import from QR PNG
	migText, errOut, err := runFob("", "--vault", "qrtest", "export", "--format", "google", "--yes")
	if err != nil {
		t.Fatalf("google export failed: err=%v errOut=%q", err, errOut)
	}

	migLine := strings.TrimSpace(migText)
	migPNG := filepath.Join(tmpDir, "migration.png")
	writeQR(migPNG, migLine, false)

	// fob new should reject migration QR with an actionable hint
	_, errOut, err = runFob("", "--vault", "qrtest", "new", migPNG)
	if err == nil || !strings.Contains(errOut, "fob import") {
		t.Fatalf(
			"expected fob new to redirect migration QR to fob import, err=%v errOut=%q",
			err,
			errOut,
		)
	}

	// fob import should decode migration QR image cleanly
	out, errOut, err = runFob("", "--vault", "qr-restored", "import", migPNG)
	if err != nil || !strings.Contains(errOut, "Imported 2 TOTP accounts") {
		t.Fatalf("fob import migration.png failed: err=%v out=%q errOut=%q", err, out, errOut)
	}

	out, errOut, err = runFob("", "--vault", "qr-restored", "ls")
	if err != nil || out != "QRApp:alice\nQRJpeg:bob\n" {
		t.Fatalf("qr-restored ls mismatch: err=%v out=%q errOut=%q", err, out, errOut)
	}

	// Multi-part Google migration batch across mixed PNG and JPEG QR images
	var batchLines strings.Builder

	for i := range 11 {
		secret := base32.StdEncoding.WithPadding(base32.NoPadding).
			EncodeToString(fmt.Appendf(nil, "batch-secret-%02d", i))
		fmt.Fprintf(
			&batchLines,
			"otpauth://totp/Batch%02d:u%02d?secret=%s&issuer=Batch%02d\n",
			i,
			i,
			secret,
			i,
		)
	}

	out, errOut, err = runFob(batchLines.String(), "--vault", "qrbatch", "import", "-")
	if err != nil || !strings.Contains(errOut, "Imported 11 TOTP accounts") {
		t.Fatalf("batch seed import failed: err=%v out=%q errOut=%q", err, out, errOut)
	}

	batchMig, errOut, err := runFob(
		"",
		"--vault",
		"qrbatch",
		"export",
		"--format",
		"google",
		"--yes",
	)
	if err != nil {
		t.Fatalf("batch google export failed: err=%v errOut=%q", err, errOut)
	}

	parts := strings.Split(strings.TrimSpace(batchMig), "\n")
	if len(parts) != 2 {
		t.Fatalf("expected 2 Google migration parts, got %d", len(parts))
	}

	part1 := filepath.Join(tmpDir, "batch-1.png")
	part2 := filepath.Join(tmpDir, "batch-2.jpg")

	writeQR(part1, parts[0], false)
	writeQR(part2, parts[1], true)

	// Incomplete single part must fail
	if _, _, err := runFob("", "--vault", "qrbatch-restored", "import", part1); err == nil {
		t.Fatal("expected incomplete multi-part migration QR import to fail")
	}

	// Both parts together (PNG + JPEG) must succeed
	out, errOut, err = runFob("", "--vault", "qrbatch-restored", "import", part1, part2)
	if err != nil || !strings.Contains(errOut, "Imported 11 TOTP accounts") {
		t.Fatalf("multi-part QR import failed: err=%v out=%q errOut=%q", err, out, errOut)
	}
}

func TestCLIHelp(t *testing.T) {
	t.Parallel()

	var outBuf, errBuf bytes.Buffer

	cliApp := app.CreateCLIApp(strings.NewReader(""), &outBuf, &errBuf)
	if err := cliApp.Run(t.Context(), []string{config.AppName, "--help"}); err != nil {
		t.Fatalf("help failed: %v", err)
	}

	out := outBuf.String()
	for _, want := range []string{
		"USAGE:",
		"ACCOUNTS:",
		"BACKUPS:",
		"MANAGEMENT:",
		"code",
		"new, add",
		"ls, list",
		"vault",
		"completion",
		"GLOBAL OPTIONS:",
		"--help",
		"--version",
		"--search",
		"--privacy",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("help output missing %q:\n%s", want, out)
		}
	}

	for _, unwanted := range []string{"--copy", "--raw", "--next", "--min-validity", "--json", "  vaults\n"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("root help should not contain %q:\n%s", unwanted, out)
		}
	}
}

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
