//nolint:testpackage // Exercise private header and migration helpers.
package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayoisaiah/fob/pkg/config"
)

const (
	testIssuer  = "github"
	testAccount = "work"
	testSecret  = "JBSWY3DPEHPK3PXP"
	testSecret2 = "GEZDGNBVGY3TQOJQ"
	testSecret3 = "MZXW6YTB"
	oldIssuer   = "old"
)

func TestVault_RoundTripAndSecurity(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "vault.enc")

	v, err := Load(vaultPath, "correct-horse-battery")
	if err != nil {
		t.Fatalf("Load new vault failed: %v", err)
	}

	err = v.Add(&config.NewOpts{
		Issuer:    testIssuer,
		Account:   testAccount,
		Secret:    "jbsw y3dp ehp k3px p===",
		Digits:    6,
		Period:    30,
		Algorithm: config.AlgoSHA256,
	})
	if err != nil {
		t.Fatalf("Add failed: %v", err)
	}

	if !Exists(vaultPath) {
		t.Fatal("expected vault file to exist after Save")
	}

	// Verify v2 header magic
	raw, err := os.ReadFile(vaultPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	if !bytes.HasPrefix(raw, []byte(vaultMagic)) {
		t.Fatalf("expected %q header magic", vaultMagic)
	}

	// Reload with correct password
	loaded, err := Load(vaultPath, "correct-horse-battery")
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

	if item.Algorithm != config.AlgoSHA256 {
		t.Errorf("expected SHA256, got %q", item.Algorithm)
	}

	if item.Pinned {
		t.Fatal("missing pin should default to false")
	}

	if err := loaded.SetPinned(item.Label(), true); err != nil {
		t.Fatal(err)
	}

	reopened, err := Load(vaultPath, "correct-horse-battery")
	if err != nil {
		t.Fatal(err)
	}

	saved, ok := reopened.Get(item.Label())

	item.Pinned = true
	if !ok || saved != item {
		t.Fatal("pin did not round trip or changed account data")
	}

	// Wrong password must fail without modifying vault
	if _, err := Load(vaultPath, "wrong-password"); !errors.Is(err, ErrUnlockFailed) {
		t.Fatalf("expected ErrUnlockFailed, got %v", err)
	}

	// Tampered ciphertext must fail
	tampered := bytes.Clone(raw)
	tampered[len(tampered)-1] ^= 0xff

	tamperedPath := filepath.Join(dir, "tampered.enc")
	if err := os.WriteFile(tamperedPath, tampered, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(tamperedPath, "correct-horse-battery"); !errors.Is(err, ErrUnlockFailed) {
		t.Fatalf("expected ErrUnlockFailed on tampered ciphertext, got %v", err)
	}

	// Tampered header (AAD) must also fail
	tamperedHeader := bytes.Clone(raw)
	tamperedHeader[16] ^= 0xff // flip salt byte

	tamperedHeaderPath := filepath.Join(dir, "tampered-hdr.enc")
	if err := os.WriteFile(tamperedHeaderPath, tamperedHeader, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(tamperedHeaderPath, "correct-horse-battery"); !errors.Is(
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

	if _, err := Load(truncPath, "correct-horse-battery"); !errors.Is(err, ErrCorruptVault) {
		t.Fatalf("expected ErrCorruptVault on truncated file, got %v", err)
	}
}

func TestVault_LegacyV1Migration(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "vault.enc")
	password := "legacy-pass"

	legacyVault := Vault{
		Version: 1,
		Items: map[string]Item{
			"aws:root": {
				Issuer:    "aws",
				Account:   "root",
				Secret:    testSecret,
				Digits:    6,
				Period:    30,
				Algorithm: config.AlgoSHA1,
				Type:      config.TypeTOTP,
			},
		},
	}

	plaintext, err := json.Marshal(legacyVault)
	if err != nil {
		t.Fatal(err)
	}

	enc, err := encrypt(plaintext, deriveLegacySHA256Key(password), nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(vaultPath, enc, 0o600); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(vaultPath, password)
	if err != nil {
		t.Fatalf("Load legacy vault failed: %v", err)
	}

	if _, ok := loaded.Get("aws:root"); !ok {
		t.Fatal("expected aws:root after migration")
	}

	rawAfter, err := os.ReadFile(vaultPath)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.HasPrefix(rawAfter, []byte(vaultMagic)) {
		t.Fatal("expected vault file to be upgraded to v2 format")
	}

	if _, err := loadAndMigrateV1(vaultPath, password, enc); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("stale migration: %v", err)
	}
}

func TestVault_Operations(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "vault.enc")

	v, err := Load(vaultPath, "pass")
	if err != nil {
		t.Fatal(err)
	}

	// Invalid secret rejected and not leaked
	secretBad := "!!!!!BADSECRET"

	err = v.Add(&config.NewOpts{
		Issuer: "test",
		Secret: secretBad,
		Digits: 6,
		Period: 30,
	})
	if err == nil {
		t.Fatal("expected error for invalid secret")
	}

	if strings.Contains(err.Error(), secretBad) {
		t.Errorf("error leaked secret: %v", err)
	}

	// Add two accounts under github
	if err := v.Add(&config.NewOpts{
		Issuer:  testIssuer,
		Account: testAccount,
		Secret:  testSecret,
		Digits:  6,
		Period:  30,
	}); err != nil {
		t.Fatal(err)
	}

	if err := v.Add(&config.NewOpts{
		Issuer:  testIssuer,
		Account: "personal",
		Secret:  testSecret2,
		Digits:  6,
		Period:  30,
	}); err != nil {
		t.Fatal(err)
	}

	// Duplicate label without --force
	err = v.Add(&config.NewOpts{
		Issuer:  testIssuer,
		Account: testAccount,
		Secret:  "MFRGGZDFMZTWQ2LK",
		Digits:  6,
		Period:  30,
	})
	if err == nil {
		t.Fatal("expected duplicate auth error")
	}

	// Duplicate secret under different label
	err = v.Add(&config.NewOpts{
		Issuer:  "gitlab",
		Account: testAccount,
		Secret:  "jbswy3dpehpk3pxp",
		Digits:  6,
		Period:  30,
	})
	if err == nil {
		t.Fatal("expected duplicate secret error")
	}

	// Overwrite with --force
	if err := v.Add(&config.NewOpts{
		Issuer:  testIssuer,
		Account: testAccount,
		Secret:  "MFRGGZDFMZTWQ2LK",
		Digits:  6,
		Period:  30,
		Force:   true,
	}); err != nil {
		t.Fatalf("force overwrite failed: %v", err)
	}

	// Find & List sorted order
	matches := v.Find(testIssuer)
	if len(matches) != 2 || matches[0].Label() != "github:personal" ||
		matches[1].Label() != "github:work" {
		t.Fatalf("unexpected Find results: %+v", matches)
	}

	// Remove
	if err := v.Remove("github:personal"); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}

	if len(v.List()) != 1 {
		t.Fatalf("expected 1 item after Remove, got %d", len(v.List()))
	}

	if err := v.Remove("nonexistent"); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("expected ErrItemNotFound, got %v", err)
	}
}

func TestStaleVault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.enc")
	load := func() *Vault {
		t.Helper()

		v, err := Load(path, "pass")
		if err != nil {
			t.Fatal(err)
		}

		return v
	}
	first, second := load(), load()

	first.Items["one"] = Item{Issuer: "one"}
	if err := first.Save(); err != nil {
		t.Fatal(err)
	}

	if err := second.Save(); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("second creator: %v", err)
	}

	stale := load()

	first.Items["two"] = Item{Issuer: "two"}
	if err := first.Save(); err != nil {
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

	for _, offset := range []int{6, 10, 14} {
		header := encodeHeader(defaultArgon2Params(), make([]byte, defaultSaltLen))

		header[offset] = 255
		if _, _, _, _, err := decodeHeader(header); !errors.Is(err, ErrCorruptVault) {
			t.Errorf("accepted excessive parameter at offset %d", offset)
		}
	}
}

func TestStageImportAtomic(t *testing.T) {
	t.Parallel()

	v := Vault{Items: map[string]Item{oldIssuer: {Issuer: oldIssuer, Secret: testSecret3}}}

	entries := []config.NewOpts{
		{Issuer: "new", Secret: testSecret, Period: 30, Digits: 6},
		{Issuer: oldIssuer, Secret: testSecret2, Period: 30, Digits: 6, Force: true},
	}
	if err := v.StageImport(entries); err == nil || len(v.Items) != 1 ||
		v.Items[oldIssuer].Secret != testSecret3 {
		t.Fatal("conflicting import changed vault")
	}

	if err := v.StageImport(entries[:1]); err != nil || len(v.Items) != 2 {
		t.Fatalf("stage: %v", err)
	}
}

func TestStageImportSkipDuplicates(t *testing.T) {
	t.Parallel()

	v := Vault{Items: map[string]Item{
		oldIssuer: {Issuer: oldIssuer, Secret: testSecret3},
	}}

	created := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	entries := []config.NewOpts{
		{
			Issuer: oldIssuer,
			Secret: testSecret2,
			Period: 30,
			Digits: 6,
		}, // duplicate label
		{
			Issuer: "alias",
			Secret: "mzxw6ytb",
			Period: 30,
			Digits: 6,
		}, // duplicate secret
		{
			Issuer:    "fresh",
			Secret:    testSecret,
			Period:    30,
			Digits:    6,
			Pinned:    true,
			CreatedAt: created,
		}, // new
	}

	res, err := v.StageImportWithOptions(entries, true)
	if err != nil {
		t.Fatalf("StageImportWithOptions failed: %v", err)
	}

	if res.Imported != 1 || res.Duplicates != 2 {
		t.Fatalf("unexpected ImportResult: %+v", res)
	}

	item, ok := v.Items["fresh"]
	if !ok || !item.Pinned || !item.CreatedAt.Equal(created) {
		t.Fatalf("expected pinned and createdAt preserved, got %+v", item)
	}
}
