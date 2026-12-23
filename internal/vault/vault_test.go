//nolint:testpackage // Exercise private header and migration helpers.
package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/internal/account"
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

	if !bytes.HasPrefix(raw, []byte(vaultMagic)) || raw[4] != vaultFileVersion {
		t.Fatalf("expected %q v3 header magic", vaultMagic)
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
	tamperedHeader[headerPrefixSize+1+idLen+passwordKDFSize] ^= 0xff // flip salt byte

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

func TestVault_InvalidMagicAndVersion(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	for _, content := range [][]byte{
		[]byte("FOBV\x01rest"),
		[]byte("FOBV\x02rest-of-file"),
		[]byte("FOBV\x04rest"),
		[]byte("FOBV\x63rest"),
		[]byte("NOTFOB"),
		[]byte("FOBV"),
		{},
	} {
		p := filepath.Join(dir, "bad.enc")
		if err := os.WriteFile(p, content, 0o600); err != nil {
			t.Fatal(err)
		}

		if _, err := OpenExisting(p, "pass"); !errors.Is(err, ErrNotFobVault) {
			t.Errorf("content %q: expected ErrNotFobVault, got %v", content, err)
		}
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

func TestRejectUnsupportedKDF(t *testing.T) {
	t.Parallel()

	salt := make([]byte, defaultSaltLen)
	nonce := make([]byte, gcmNonceLen)
	wrapped := make([]byte, wrappedDEKLen)
	payload := make([]byte, gcmNonceLen+gcmTagLen)

	var fileID, slotID [idLen]byte

	tests := []struct {
		name   string
		params argon2Params
	}{
		{
			"time too low",
			argon2Params{Time: 0, Memory: defaultArgonMemory, Threads: defaultArgonThreads},
		},
		{
			"time too high",
			argon2Params{Time: 11, Memory: defaultArgonMemory, Threads: defaultArgonThreads},
		},
		{
			"memory too low",
			argon2Params{Time: defaultArgonTime, Memory: 18 * 1024, Threads: defaultArgonThreads},
		},
		{
			"memory too high",
			argon2Params{
				Time:    defaultArgonTime,
				Memory:  1024*1024 + 1,
				Threads: defaultArgonThreads,
			},
		},
		{
			"threads too low",
			argon2Params{Time: defaultArgonTime, Memory: defaultArgonMemory, Threads: 0},
		},
		{
			"threads too high",
			argon2Params{Time: defaultArgonTime, Memory: defaultArgonMemory, Threads: 17},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			slot := Slot{
				Type:       SlotTypePassword,
				ID:         slotID,
				KDFParams:  tc.params,
				Salt:       salt,
				Nonce:      nonce,
				WrappedDEK: wrapped,
			}
			raw := append(encodeHeader(fileID, []Slot{slot}), payload...)

			if _, _, _, _, err := decodeHeader(raw); !errors.Is(err, ErrCorruptVault) {
				t.Errorf("accepted invalid KDF params %+v: got %v", tc.params, err)
			}
		})
	}
}

func TestVault_ChangePassword(t *testing.T) {
	t.Parallel()

	vaultPath := filepath.Join(t.TempDir(), "vault.enc")

	v, err := loadOrNew(vaultPath, "old-password")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if err := v.Add(account.Entry{
		Issuer:    testIssuer,
		Account:   testAccount,
		Secret:    testSecret,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
		PinOrder:  1,
	}, false); err != nil {
		t.Fatalf("Add: %v", err)
	}

	beforeRaw, err := os.ReadFile(vaultPath)
	if err != nil {
		t.Fatalf("ReadFile before: %v", err)
	}

	if _, err := v.ChangePassword("", nil); err == nil {
		t.Fatal("expected error for empty password")
	}

	if _, err := v.ChangePassword("new-password", nil); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}

	afterRaw, err := os.ReadFile(vaultPath)
	if err != nil {
		t.Fatalf("ReadFile after: %v", err)
	}

	//nolint:dogsled // Only header bytes are compared.
	beforeHeader, _, _, _, err := decodeHeader(beforeRaw)
	if err != nil {
		t.Fatalf("decodeHeader before: %v", err)
	}

	//nolint:dogsled // Only header bytes are compared.
	afterHeader, _, _, _, err := decodeHeader(afterRaw)
	if err != nil {
		t.Fatalf("decodeHeader after: %v", err)
	}

	if bytes.Equal(beforeHeader, afterHeader) {
		t.Fatal("expected a new random salt and wrapped key after password change")
	}

	if _, err := OpenExisting(vaultPath, "old-password"); !errors.Is(err, ErrUnlockFailed) {
		t.Fatalf("expected ErrUnlockFailed with old password, got %v", err)
	}

	reopened, err := OpenExisting(vaultPath, "new-password")
	if err != nil {
		t.Fatalf("OpenExisting with new password: %v", err)
	}

	item, ok := reopened.Get("github:work")
	if !ok || item.Secret != testSecret || !item.IsPinned() {
		t.Fatalf("account data lost after password change: ok=%v item=%+v", ok, item)
	}

	// Verify rollback if vault changed on disk concurrently
	other, err := OpenExisting(vaultPath, "new-password")
	if err != nil {
		t.Fatalf("OpenExisting concurrent: %v", err)
	}

	if err := other.Remove("github:work"); err != nil {
		t.Fatalf("concurrent Remove: %v", err)
	}

	if _, err := reopened.ChangePassword("third-password", nil); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("expected ErrVaultChanged, got %v", err)
	}

	// Reject password changes on a locked vault without wiping accounts on disk.
	locked, err := OpenExisting(vaultPath, "new-password")
	if err != nil {
		t.Fatalf("OpenExisting for lock test: %v", err)
	}

	if err := locked.Add(account.Entry{
		Issuer:    testIssuer,
		Account:   testAccount,
		Secret:    testSecret,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}, false); err != nil {
		t.Fatalf("Add before Lock: %v", err)
	}

	locked.Lock()

	if _, err := locked.ChangePassword("fourth-password", nil); err == nil {
		t.Fatal("expected error calling ChangePassword on locked vault")
	}

	stillIntact, err := OpenExisting(vaultPath, "new-password")
	if err != nil {
		t.Fatalf("OpenExisting after locked ChangePassword: %v", err)
	}

	if _, ok := stillIntact.Get("github:work"); !ok {
		t.Fatal("locked ChangePassword erased vault accounts on disk")
	}
}

func TestVault_ShortensYandexSecretOnOpen(t *testing.T) {
	t.Parallel()

	const (
		fullSecret = "6SB2IKNM6OBZPAVBVTOHDKS4FAAAAAAADFUTQMBTRY"
		shortKey   = "6SB2IKNM6OBZPAVBVTOHDKS4FA"
		oddSecret  = "JBSWY3DPEHPK3PXP"
		pin        = "5239"
	)

	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "vault.enc")

	v, err := NewVault(vaultPath, "correct-horse-battery")
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	// Bypass Add/Normalize to simulate a vault written before 26-byte shortening.
	items := map[string]account.Entry{
		"yandex:full": {
			Issuer:  "yandex",
			Account: "full",
			Secret:  fullSecret,
			Type:    account.TypeYandex,
			PIN:     pin,
			Digits:  8,
			Period:  30,
		},
		"yandex:odd": {
			Issuer:  "yandex",
			Account: "odd",
			Secret:  oddSecret,
			Type:    account.TypeYandex,
			PIN:     pin,
			Digits:  8,
			Period:  30,
		},
	}
	if err := v.save(items, v.slots, v.dek); err != nil {
		t.Fatalf("save: %v", err)
	}

	loaded, err := OpenExisting(vaultPath, "correct-horse-battery")
	if err != nil {
		t.Fatalf("OpenExisting: %v", err)
	}

	full, ok := loaded.Get("yandex:full")
	if !ok {
		t.Fatal("missing yandex:full")
	}

	if full.Secret != shortKey {
		t.Fatalf("Secret = %q, want %q", full.Secret, shortKey)
	}

	code, err := full.GenerateAt(time.Unix(1641559648, 0))
	if err != nil {
		t.Fatalf("GenerateAt: %v", err)
	}

	if code != "umozdicq" {
		t.Fatalf("code = %q, want %q", code, "umozdicq")
	}

	odd, ok := loaded.Get("yandex:odd")
	if !ok {
		t.Fatal("missing yandex:odd")
	}

	if odd.Secret != oddSecret {
		t.Fatalf("odd secret changed from %q to %q", oddSecret, odd.Secret)
	}
}

func loadOrNew(path, password string) (*Vault, error) {
	v, err := OpenExisting(path, password)
	if errors.Is(err, os.ErrNotExist) {
		return NewVault(path, password)
	}

	return v, err
}
