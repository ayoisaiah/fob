//nolint:testpackage // Verify vault file permissions, temp-file cleanup, error redaction, and keychain failures.
package vault

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ayoisaiah/fob/internal/account"
)

type failingKeychain struct {
	err error
}

func (f failingKeychain) Set(string, []byte) error   { return f.err }
func (f failingKeychain) Get(string) ([]byte, error) { return nil, f.err }
func (f failingKeychain) Delete(string) error        { return f.err }

func TestSecurity_ErrorRedaction(t *testing.T) {
	t.Parallel()

	const (
		synthPass   = "SYNTH-MASTER-PASS-998877"
		synthSecret = "BAD!SECRET!CANARY!VALUE"
		synthBackup = "SYNTH-BACKUP-PASS-445566"
		issuer      = "svc"
	)

	path := filepath.Join(t.TempDir(), "vault.enc")

	v, err := NewVault(path, synthPass)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Lock()

	if err := v.Add(account.Entry{Issuer: issuer, Secret: synthSecret}, false); err == nil {
		t.Fatal("expected invalid secret error")
	} else if strings.Contains(err.Error(), synthSecret) {
		t.Fatalf("Add leaked secret in error: %v", err)
	}

	if err := v.Add(account.Entry{Issuer: issuer, Secret: testSecret}, false); err != nil {
		t.Fatal(err)
	}

	if _, err := OpenExisting(path, synthPass+"-wrong"); err == nil {
		t.Fatal("expected wrong password error")
	} else if strings.Contains(err.Error(), synthPass) {
		t.Fatalf("OpenExisting leaked password in error: %v", err)
	}

	raw, err := MarshalEncryptedBackup([]account.Entry{
		{Issuer: issuer, Secret: testSecret, Digits: 6, Period: 30},
	}, synthBackup)
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := UnmarshalEncryptedBackup(raw, func() (string, error) {
		return synthBackup + "-wrong", nil
	}); err == nil {
		t.Fatal("expected backup wrong password error")
	} else if strings.Contains(err.Error(), synthBackup) || strings.Contains(err.Error(), testSecret) {
		t.Fatalf("UnmarshalEncryptedBackup leaked password or secret: %v", err)
	}
}

func TestSecurity_PermissionsTempCleanupAndKeychainFailure(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "vaults")
	path := filepath.Join(dir, "vault.enc")

	v, err := NewVault(path, "pass")
	if err != nil {
		t.Fatal(err)
	}
	defer v.Lock()

	const issuer = "svc"

	if err := v.Add(account.Entry{Issuer: issuer, Secret: testSecret}, false); err != nil {
		t.Fatal(err)
	}

	// Verify no leftover temp files after save.
	assertNoTempFiles := func(t *testing.T) {
		t.Helper()

		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}

		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "fob-save-") {
				t.Fatalf("leftover temp file found: %s", e.Name())
			}
		}
	}
	assertNoTempFiles(t)

	// Verify Unix directory and file modes.
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(dir); err != nil {
			t.Fatal(err)
		} else if mode := info.Mode().Perm(); mode != 0o700 {
			t.Fatalf("vault dir mode = %#o, want 0o700", mode)
		}

		if info, err := os.Stat(path); err != nil {
			t.Fatal(err)
		} else if mode := info.Mode().Perm(); mode != 0o600 {
			t.Fatalf("vault file mode = %#o, want 0o600", mode)
		}
	}

	// Force stale-write failure and confirm no temp file lingers.
	other, err := OpenExisting(path, "pass")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Lock()

	if err := other.Add(account.Entry{Issuer: "ext", Secret: testSecret2}, false); err != nil {
		t.Fatal(err)
	}

	if err := v.Remove(issuer); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("expected ErrVaultChanged, got %v", err)
	}

	assertNoTempFiles(t)

	// Verify keychain failure paths never unlock the vault or report enabled.
	if err := other.EnableKeychain(failingKeychain{err: ErrKeychainUnavailable}); err == nil {
		t.Fatal("expected EnableKeychain failure with unavailable keychain")
	}

	if enabled, err := KeychainEnabled(path, failingKeychain{err: ErrKeychainUnavailable}); err != nil ||
		enabled {
		t.Fatalf(
			"expected KeychainEnabled=false without keychain slot, got enabled=%v err=%v",
			enabled,
			err,
		)
	}

	if _, err := OpenWithKeychain(path, failingKeychain{err: os.ErrNotExist}); !errors.Is(
		err,
		ErrKeychainDisabled,
	) {
		t.Fatalf("expected ErrKeychainDisabled on missing keychain entry, got %v", err)
	}
}

func TestUnmarshalEncryptedBackupRejectsExcessiveArgon2BeforePrompt(t *testing.T) {
	t.Parallel()

	fileID, err := generateID("file id")
	if err != nil {
		t.Fatal(err)
	}

	slotID, err := generateID("slot id")
	if err != nil {
		t.Fatal(err)
	}

	raw := encodeHeader(fileID, []Slot{{
		Type: SlotTypePassword,
		ID:   slotID,
		KDFParams: argon2Params{
			Time:    maxBackupArgonTime + 1,
			Memory:  maxBackupArgonMemory + 1024,
			Threads: 1,
		},
		Salt:       make([]byte, defaultSaltLen),
		Nonce:      make([]byte, gcmNonceLen),
		WrappedDEK: make([]byte, wrappedDEKLen),
	}})

	prompted := false

	_, _, err = UnmarshalEncryptedBackup(raw, func() (string, error) {
		prompted = true
		return "secret", nil
	})
	if err == nil || !errors.Is(err, ErrCorruptVault) {
		t.Fatalf("expected ErrCorruptVault for excessive backup KDF params, got %v", err)
	}

	if prompted {
		t.Fatal("passwordFn must not be called when backup Argon2 params exceed budget")
	}
}
