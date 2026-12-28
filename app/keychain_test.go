//nolint:testpackage // Inject fake keychain for CLI unlock tests.
package app

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/adrg/xdg"

	"github.com/ayoisaiah/fob/internal/vault"
)

type fakeKeychain struct {
	getErr    error
	deleteErr error
	data      map[string][]byte
	mu        sync.Mutex
}

func newFakeKeychain() *fakeKeychain {
	return &fakeKeychain{data: make(map[string][]byte)}
}

func (f *fakeKeychain) Set(account string, key []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.data[account] = bytes.Clone(key)

	return nil
}

func (f *fakeKeychain) Get(account string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.getErr != nil {
		return nil, f.getErr
	}

	k, ok := f.data[account]
	if !ok {
		return nil, os.ErrNotExist
	}

	return bytes.Clone(k), nil
}

func (f *fakeKeychain) Delete(account string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.deleteErr != nil {
		return f.deleteErr
	}

	delete(f.data, account)

	return nil
}

func TestKeychainCommandsAndUnlockOrder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("NO_COLOR", "1")
	t.Setenv("FOB_PASS", "initial-pass")
	xdg.Reload()
	t.Cleanup(xdg.Reload)

	kc := newFakeKeychain()
	prevKC := newKeychain
	newKeychain = func() vault.Keychain { return kc }

	t.Cleanup(func() { newKeychain = prevKC })

	run := func(stdin string, args ...string) (string, error) {
		var out, errOut bytes.Buffer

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

		cli := CreateCLIApp(strings.NewReader(stdin), &out, &errOut)
		err := cli.Run(t.Context(), append([]string{appName}, args...))

		return out.String() + errOut.String(), err
	}

	// Create vault with one item.
	if out, err := run("JBSWY3DPEHPK3PXP\n", "new", "github:me"); err != nil {
		t.Fatalf("new failed: %v\n%s", err, out)
	}

	checkStatus := func(want string) {
		t.Helper()

		out, err := run("", "vault", "keychain", "status")
		if err != nil || !strings.Contains(out, want) || strings.Contains(out, "slot") {
			t.Fatalf("vault keychain status: want %s, got %q, %v", want, out, err)
		}
	}

	checkStatus("disabled")

	for range 2 {
		out, err := run("", "vault", "keychain", "enable")
		if err != nil || !strings.Contains(out, "any program running as you") {
			t.Fatalf("vault keychain enable: %v\n%s", err, out)
		}
	}

	if len(kc.data) != 1 {
		t.Fatal("repeated enable should store one credential")
	}

	checkStatus("enabled")

	kc.getErr = vault.ErrKeychainUnavailable
	for _, action := range []string{"status", "enable", "disable"} {
		if _, err := run("", "vault", "keychain", action); !errors.Is(
			err,
			vault.ErrKeychainUnavailable,
		) {
			t.Fatalf("vault keychain %s should report an unavailable keychain, got %v", action, err)
		}
	}

	kc.getErr = nil

	// Unlock without FOB_PASS uses keychain slot.
	t.Setenv("FOB_PASS", "")

	codeOut, err := run("", "code", "github", "--raw")
	if err != nil {
		t.Fatalf("keychain unlock failed: %v\n%s", err, codeOut)
	}

	if len(strings.TrimSpace(codeOut)) != 6 {
		t.Fatalf("expected 6-digit code, got %q", codeOut)
	}

	t.Setenv("FOB_PASS", "wrong-password")

	if _, err := run("", "vault", "keychain", "disable"); !errors.Is(err, vault.ErrUnlockFailed) {
		t.Fatalf("expected incorrect password to prevent disabling keychain unlock, got %v", err)
	}

	checkStatus("enabled")
	t.Setenv("FOB_PASS", "initial-pass")

	// --password forces a prompt even when FOB_PASS and keychain unlock are available.
	if _, err := run("", "--password", "ls"); !errors.Is(err, ErrNoTTY) ||
		strings.Contains(err.Error(), "FOB_PASS") {
		t.Fatalf("expected --password to prompt without suggesting FOB_PASS, got %v", err)
	}

	// The vault change must survive a failure to delete the credential.
	kc.deleteErr = vault.ErrKeychainUnavailable

	rmOut, err := run("", "vault", "keychain", "disable")
	if err != nil {
		t.Fatalf("vault keychain disable failed: %v\n%s", err, rmOut)
	}

	if !strings.Contains(rmOut, "Keychain unlock is disabled.") {
		t.Fatalf("expected disabled confirmation in output, got %q", rmOut)
	}

	if !strings.Contains(rmOut, "warning:") || !strings.Contains(rmOut, "fob/") {
		t.Fatalf("missing manual cleanup warning: %q", rmOut)
	}

	checkStatus("disabled")

	t.Setenv("FOB_NEW_PASS", "updated-pass")

	passwdOut, err := run("", "vault", "passwd")
	if err != nil {
		t.Fatalf("vault passwd failed: %v\n%s", err, passwdOut)
	}

	if !strings.Contains(passwdOut, "password for vault") {
		t.Fatalf("expected password update confirmation in output, got %q", passwdOut)
	}

	// Open with new password succeeds.
	t.Setenv("FOB_PASS", "updated-pass")

	if out, err := run("", "code", "github", "--raw"); err != nil {
		t.Fatalf("unlock with new password failed: %v\n%s", err, out)
	}

	// Encrypted export writes a v3 FOBV file; import reads it back.
	exportPath := filepath.Join(dir, "backup.fob")

	t.Setenv("FOB_BACKUP_PASS", "export-secret")

	if out, err := run("", "export", "--format", "fob", "--output", exportPath); err != nil {
		t.Fatalf("export failed: %v\n%s", err, out)
	}

	raw, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(raw, []byte("FOBV")) || raw[4] != 3 {
		t.Fatalf("expected exported file to be FOBV v3")
	}

	if out, err := run("", "import", "--dry-run", exportPath); err != nil {
		t.Fatalf("import dry-run failed: %v\n%s", err, out)
	}
}
