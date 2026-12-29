//nolint:testpackage // Exercise private header helpers.
package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/vaultfile"
)

const (
	testIssuer  = "github"
	testAccount = "work"
	testSecret  = "JBSWY3DPEHPK3PXP"
	testSecret2 = "GEZDGNBVGY3TQOJQ"
	testSecret3 = "MZXW6YTB"
	testSecret4 = "MFRGGZDFMZTWQ2LK"
	oldIssuer   = "old"
	testGitLab  = "gitlab"
)

func TestVault_RoundTripAndSecurity(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "vault.enc")

	v, err := loadOrNew(vaultPath, "correct-horse-battery")
	if err != nil {
		t.Fatalf("Load new vault failed: %v", err)
	}

	err = v.Add(account.Entry{
		Issuer:    testIssuer,
		Account:   testAccount,
		Secret:    "jbsw y3dp ehp k3px p===",
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA256,
	}, false)
	if err != nil {
		t.Fatalf("Add failed: %v", err)
	}

	if !Exists(vaultPath) {
		t.Fatal("expected vault file to exist after Save")
	}

	// Verify v3 header magic and version
	raw, err := os.ReadFile(vaultPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	if !bytes.HasPrefix(raw, []byte(vaultfile.VaultMagic)) ||
		raw[4] != vaultfile.VaultFileVersion {
		t.Fatalf("expected %q v3 header magic", vaultfile.VaultMagic)
	}

	// Reload with correct password
	loaded, err := loadOrNew(vaultPath, "correct-horse-battery")
	if err != nil {
		t.Fatalf("Load existing vault failed: %v", err)
	}

	item, ok := loaded.Get("github:work")
	if !ok {
		t.Fatal("expected github:work in loaded vault")
	}

	if item.Secret != testSecret {
		t.Errorf("expected normalized secret, got %q", item.Secret)
	}

	if item.Algorithm != account.AlgoSHA256 {
		t.Errorf("expected SHA256, got %q", item.Algorithm)
	}

	if item.IsPinned() {
		t.Fatal("missing pin should default to false")
	}

	if err := loaded.SetPins([]string{item.Label()}); err != nil {
		t.Fatal(err)
	}

	reopened, err := loadOrNew(vaultPath, "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}

	saved, ok := reopened.Get(item.Label())

	item.PinOrder = 1
	if !ok || saved != item {
		t.Fatal("pin did not round trip or changed account data")
	}

	// Wrong password must fail without modifying vault
	if _, err := loadOrNew(vaultPath, "wrong-password"); !errors.Is(err, ErrUnlockFailed) {
		t.Fatalf("expected ErrUnlockFailed, got %v", err)
	}

	// Tampered ciphertext must fail
	tampered := bytes.Clone(raw)
	tampered[len(tampered)-1] ^= 0xff

	tamperedPath := filepath.Join(dir, "tampered.enc")
	if err := os.WriteFile(tamperedPath, tampered, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := loadOrNew(tamperedPath, "correct-horse-battery"); !errors.Is(
		err,
		ErrUnlockFailed,
	) {
		t.Fatalf("expected ErrUnlockFailed on tampered ciphertext, got %v", err)
	}

	// Tampered header (AAD) must also fail
	tamperedHeader := bytes.Clone(raw)
	tamperedHeader[vaultfile.HeaderPrefixSize+1+vaultfile.IDLen+vaultfile.PasswordKDFSize] ^= 0xff // flip salt byte

	tamperedHeaderPath := filepath.Join(dir, "tampered-hdr.enc")
	if err := os.WriteFile(tamperedHeaderPath, tamperedHeader, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := loadOrNew(tamperedHeaderPath, "correct-horse-battery"); !errors.Is(
		err,
		ErrUnlockFailed,
	) {
		t.Fatalf("expected ErrUnlockFailed on tampered header, got %v", err)
	}

	// Truncated file must fail
	truncPath := filepath.Join(dir, "trunc.enc")
	if err := os.WriteFile(truncPath, raw[:10], 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := loadOrNew(truncPath, "correct-horse-battery"); !errors.Is(err, ErrCorruptVault) {
		t.Fatalf("expected ErrCorruptVault on truncated file, got %v", err)
	}
}

func TestOpenExistingRejectsNonVault(t *testing.T) {
	t.Parallel()

	p := filepath.Join(t.TempDir(), "bad.enc")
	if err := os.WriteFile(p, []byte("NOTFOB"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := OpenExisting(p, "pass"); !errors.Is(err, ErrNotFobVault) {
		t.Errorf("expected ErrNotFobVault, got %v", err)
	}
}

func TestStaleVault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.enc")
	load := func() *Vault {
		t.Helper()

		v, err := loadOrNew(path, "pass")
		if err != nil {
			t.Fatal(err)
		}

		return v
	}
	first, second := load(), load()

	first.Items["one"] = account.Entry{Issuer: "one"}
	if err := first.save(first.Items, first.slots, first.dek); err != nil {
		t.Fatal(err)
	}

	if err := second.save(second.Items, second.slots, second.dek); !errors.Is(
		err,
		ErrVaultChanged,
	) {
		t.Fatalf("second creator: %v", err)
	}

	stale := load()

	first.Items["two"] = account.Entry{Issuer: "two"}
	if err := first.save(first.Items, first.slots, first.dek); err != nil {
		t.Fatal(err)
	}

	if err := stale.Remove("one"); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("stale removal: %v", err)
	}

	if len(load().Items) != 2 {
		t.Fatal("lost a committed account")
	}
}

func loadOrNew(path, password string) (*Vault, error) {
	v, err := OpenExisting(path, password)
	if errors.Is(err, os.ErrNotExist) {
		return NewVault(path, password)
	}

	return v, err
}
