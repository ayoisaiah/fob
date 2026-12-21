//nolint:testpackage // Exercise private header and migration helpers.
package vault

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

func TestVault_Operations(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "vault.enc")

	v, err := loadOrNew(vaultPath, "pass")
	if err != nil {
		t.Fatal(err)
	}

	// Invalid secret rejected and not leaked
	secretBad := "!!!!!BADSECRET"

	err = v.Add(account.Entry{
		Issuer: "test",
		Secret: secretBad,
		Digits: 6,
		Period: 30,
	}, false)
	if err == nil {
		t.Fatal("expected error for invalid secret")
	}

	if strings.Contains(err.Error(), secretBad) {
		t.Errorf("error leaked secret: %v", err)
	}

	// Add two accounts under github
	if err := v.Add(account.Entry{
		Issuer:  testIssuer,
		Account: testAccount,
		Secret:  testSecret,
		Digits:  6,
		Period:  30,
	}, false); err != nil {
		t.Fatal(err)
	}

	if err := v.Add(account.Entry{
		Issuer:  testIssuer,
		Account: "personal",
		Secret:  testSecret2,
		Digits:  6,
		Period:  30,
	}, false); err != nil {
		t.Fatal(err)
	}

	// Duplicate label without --force
	err = v.Add(account.Entry{
		Issuer:  testIssuer,
		Account: testAccount,
		Secret:  testSecret4,
		Digits:  6,
		Period:  30,
	}, false)
	if err == nil {
		t.Fatal("expected duplicate auth error")
	}

	// Duplicate secret under different label
	err = v.Add(account.Entry{
		Issuer:  testGitLab,
		Account: testAccount,
		Secret:  "jbswy3dpehpk3pxp",
		Digits:  6,
		Period:  30,
	}, false)
	if err == nil {
		t.Fatal("expected duplicate secret error")
	}

	// Overwrite with --force
	if err := v.Add(account.Entry{
		Issuer:  testIssuer,
		Account: testAccount,
		Secret:  testSecret4,
		Digits:  6,
		Period:  30,
	}, true); err != nil {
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

func TestFindTieredExact(t *testing.T) {
	const (
		ghMixed       = "GitHub"
		ghWorkMixed   = "GitHub:work"
		ghPersonalLow = "github:personal"
		glWork        = "gitlab:work"
	)

	v := &Vault{
		Items: map[string]account.Entry{
			ghMixed:       {Issuer: ghMixed},
			ghPersonalLow: {Issuer: testIssuer, Account: "personal"},
			ghWorkMixed:   {Issuer: ghMixed, Account: testAccount},
			glWork:        {Issuer: testGitLab, Account: testAccount},
		},
	}

	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{"empty query", "   ", nil},
		{"exact label wins over issuer", ghMixed, []string{ghMixed}},
		{"case-insensitive exact label wins over issuer", testIssuer, []string{ghMixed}},
		{"exact case-sensitive label with account", ghWorkMixed, []string{ghWorkMixed}},
		{"case-insensitive label with account", "github:WORK", []string{ghWorkMixed}},
		{"case-insensitive issuer returns all sorted", "GITLAB", []string{glWork}},
		{"partial prefix does not match", "git", nil},
		{"fuzzy query does not match", "ghwk", nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			matches := v.Find(tc.query)
			if len(matches) != len(tc.want) {
				t.Fatalf(
					"Find(%q) returned %d matches (%+v), want %v",
					tc.query,
					len(matches),
					matches,
					tc.want,
				)
			}

			for i, want := range tc.want {
				if matches[i].Label() != want {
					t.Errorf("Find(%q)[%d] = %q, want %q", tc.query, i, matches[i].Label(), want)
				}
			}
		})
	}

	// Case-insensitive issuer tie returns all matching issuer accounts.
	delete(v.Items, ghMixed)

	matches := v.Find(testIssuer)
	if len(matches) != 2 || matches[0].Label() != ghWorkMixed ||
		matches[1].Label() != ghPersonalLow {
		t.Fatalf("expected both github issuer accounts sorted, got %+v", matches)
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
	if err := first.save(first.Items, first.slots); err != nil {
		t.Fatal(err)
	}

	if err := second.save(second.Items, second.slots); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("second creator: %v", err)
	}

	stale := load()

	first.Items["two"] = account.Entry{Issuer: "two"}
	if err := first.save(first.Items, first.slots); err != nil {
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

func TestLabelLimits(t *testing.T) {
	t.Parallel()

	issuer, acct := strings.Repeat("界", 32), strings.Repeat("é", 64)
	entry := account.Entry{
		Issuer:  issuer,
		Account: acct,
		Secret:  testSecret,
		Period:  30,
		Digits:  6,
	}

	v := Vault{Items: make(map[string]account.Entry)}
	if _, err := stageImport(v.Items, []account.Entry{entry}, false); err != nil {
		t.Fatalf("at limits: %v", err)
	}

	for _, tc := range []struct{ field, issuer, account string }{
		{"issuer", issuer + "x", acct},
		{"account", issuer, acct + "x"},
	} {
		invalid := entry
		invalid.Issuer, invalid.Account = tc.issuer, tc.account

		if err := v.Add(invalid, true); err == nil || !strings.Contains(err.Error(), tc.field) {
			t.Fatalf("add with long %s: %v", tc.field, err)
		}

		if _, err := PreviewImport([]account.Entry{invalid}, false); err == nil ||
			!strings.Contains(err.Error(), tc.field) {
			t.Fatalf("import with long %s: %v", tc.field, err)
		}

		renamed := v.Items[entry.Label()]
		renamed.Issuer, renamed.Account = tc.issuer, tc.account

		if _, err := v.Update(entry.Label(), renamed); err == nil ||
			!strings.Contains(err.Error(), tc.field) {
			t.Fatalf("rename with long %s: %v", tc.field, err)
		}
	}
}

func TestStageImportAtomic(t *testing.T) {
	t.Parallel()

	v := Vault{Items: map[string]account.Entry{oldIssuer: {Issuer: oldIssuer, Secret: testSecret3}}}

	entries := []account.Entry{
		{Issuer: "new", Secret: testSecret, Period: 30, Digits: 6},
		{Issuer: oldIssuer, Secret: testSecret2, Period: 30, Digits: 6},
	}
	if _, err := v.Import(entries, false); err == nil || len(v.Items) != 1 ||
		v.Items[oldIssuer].Secret != testSecret3 {
		t.Fatal("conflicting import changed vault")
	}

	v2 := map[string]account.Entry{oldIssuer: {Issuer: oldIssuer, Secret: testSecret3}}
	if _, err := stageImport(v2, entries[:1], false); err != nil || len(v2) != 2 {
		t.Fatalf("stage: %v", err)
	}
}

func TestStageImportSkipDuplicates(t *testing.T) {
	t.Parallel()

	v := Vault{Items: map[string]account.Entry{
		oldIssuer: {Issuer: oldIssuer, Secret: testSecret3},
	}}

	created := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	entries := []account.Entry{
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
			PinOrder:  1,
			CreatedAt: created,
		}, // new
	}

	res, err := stageImport(v.Items, entries, true)
	if err != nil {
		t.Fatalf("stageImport failed: %v", err)
	}

	if res.Imported != 1 || res.Duplicates != 2 {
		t.Fatalf("unexpected ImportResult: %+v", res)
	}

	item, ok := v.Items["fresh"]
	if !ok || !item.IsPinned() || !item.CreatedAt.Equal(created) {
		t.Fatalf("expected pinned and createdAt preserved, got %+v", item)
	}
}

func TestVault_Rename(t *testing.T) {
	t.Parallel()

	vaultPath := filepath.Join(t.TempDir(), "vault.enc")

	v, err := loadOrNew(vaultPath, "secret-pass")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := v.Add(account.Entry{
		Issuer:    testIssuer,
		Account:   testAccount,
		Secret:    testSecret,
		Digits:    8,
		Period:    60,
		Algorithm: account.AlgoSHA256,
		PinOrder:  1,
		CreatedAt: created,
	}, false); err != nil {
		t.Fatalf("Add primary: %v", err)
	}

	if err := v.Add(account.Entry{
		Issuer:    "other",
		Account:   "user",
		Secret:    testSecret2,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}, false); err != nil {
		t.Fatalf("Add secondary: %v", err)
	}

	rename := func(oldKey, issuer, acct string) (account.Entry, error) {
		it, ok := v.Get(oldKey)
		if !ok {
			return account.Entry{}, ErrItemNotFound
		}

		it.Issuer = issuer
		it.Account = acct

		return v.Update(oldKey, it)
	}

	// Rename issuer and account
	renamed, err := rename("github:work", testGitLab, "personal")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}

	if renamed.Label() != "gitlab:personal" || renamed.Secret != testSecret ||
		renamed.Digits != 8 || renamed.Period != 60 ||
		renamed.Algorithm != account.AlgoSHA256 || !renamed.IsPinned() ||
		!renamed.CreatedAt.Equal(created) {
		t.Fatalf("renamed item did not preserve fields: %+v", renamed)
	}

	if _, ok := v.Get("github:work"); ok {
		t.Fatal("old key still present after rename")
	}

	// Rename to issuer-only
	renamed, err = rename("gitlab:personal", testGitLab, "")
	if err != nil {
		t.Fatalf("Rename to issuer-only: %v", err)
	}

	if renamed.Label() != testGitLab {
		t.Fatalf("expected label 'gitlab', got %q", renamed.Label())
	}

	// No-op rename to same label
	same, err := rename(testGitLab, testGitLab, "")
	if err != nil || same.Label() != testGitLab {
		t.Fatalf("same-label rename failed: %v %+v", err, same)
	}

	// Reject duplicate target
	if _, err := rename(testGitLab, "other", "user"); err == nil {
		t.Fatal("expected error renaming onto existing account")
	}

	// Reject empty issuer
	if _, err := rename(testGitLab, "   ", "user"); err == nil {
		t.Fatal("expected error for empty issuer")
	}

	// Reject missing item
	if _, err := rename("missing", "new", ""); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("expected ErrItemNotFound, got %v", err)
	}

	// Verify persistence on reload
	reloaded, err := OpenExisting(vaultPath, "secret-pass")
	if err != nil {
		t.Fatalf("OpenExisting: %v", err)
	}

	if _, ok := reloaded.Get(testGitLab); !ok {
		t.Fatal("renamed item not persisted on disk")
	}
}

func TestVault_UpdateItem(t *testing.T) {
	t.Parallel()

	vaultPath := filepath.Join(t.TempDir(), "vault.enc")

	v, err := loadOrNew(vaultPath, "secret-pass")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	created := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	if err := v.Add(account.Entry{
		Issuer:    testIssuer,
		Account:   testAccount,
		Secret:    testSecret,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
		PinOrder:  1,
		CreatedAt: created,
	}, false); err != nil {
		t.Fatalf("Add primary: %v", err)
	}

	if err := v.Add(account.Entry{
		Issuer:    "other",
		Account:   "user",
		Secret:    testSecret2,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}, false); err != nil {
		t.Fatalf("Add secondary: %v", err)
	}

	updated, err := v.Update("github:work", account.Entry{
		Issuer:    testGitLab,
		Account:   testAccount,
		Secret:    "mzxw 6ytb",
		Digits:    8,
		Period:    60,
		Algorithm: account.AlgoSHA512,
		PinOrder:  1,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}

	if updated.Label() != "gitlab:work" || updated.Secret != testSecret3 ||
		updated.Digits != 8 || updated.Period != 60 ||
		updated.Algorithm != account.AlgoSHA512 || !updated.CreatedAt.Equal(created) {
		t.Fatalf("unexpected updated item: %+v", updated)
	}

	// Duplicate secret from another item must be rejected.
	if _, err := v.Update("gitlab:work", account.Entry{
		Issuer:    testGitLab,
		Account:   testAccount,
		Secret:    testSecret2,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}); err == nil {
		t.Fatal("expected error when updating secret to match another account")
	}

	// Invalid digits must be rejected.
	if _, err := v.Update("gitlab:work", account.Entry{
		Issuer:    testGitLab,
		Account:   testAccount,
		Secret:    testSecret3,
		Digits:    9,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}); err == nil {
		t.Fatal("expected error for invalid digits")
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

	if err := v.ChangePassword(""); err == nil {
		t.Fatal("expected error for empty password")
	}

	if err := v.ChangePassword("new-password"); err != nil {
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

	if err := reopened.ChangePassword("third-password"); !errors.Is(err, ErrVaultChanged) {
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

	if err := locked.ChangePassword("fourth-password"); err == nil {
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

func TestPinOrderPersistence(t *testing.T) {
	t.Parallel()

	vaultPath := filepath.Join(t.TempDir(), "vault.enc")

	v, err := NewVault(vaultPath, "correct-horse-battery")
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	items := []account.Entry{
		{
			Issuer:    "Alpha",
			Account:   "one",
			Secret:    testSecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
			PinOrder:  1,
		},
		{
			Issuer:    "Beta",
			Account:   "two",
			Secret:    "MFRGGZDFMZTWQ2LKNNWG23TPOBYXE43U",
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
			PinOrder:  1,
		},
		{
			Issuer:    "Gamma",
			Account:   "three",
			Secret:    "KRSXG5CTMVRXEZLUKN2XAZLSKNSWG4TFOQ",
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
	}

	for i := range items {
		if err := v.Add(items[i], false); err != nil {
			t.Fatalf("Add(%s): %v", items[i].Label(), err)
		}
	}

	const (
		alpha = "Alpha:one"
		beta  = "Beta:two"
		gamma = "Gamma:three"
	)

	if err := v.SetPins([]string{beta, alpha}); err != nil {
		t.Fatalf("SetPins: %v", err)
	}

	// Pinning a new account after explicit ordering appends at the end.
	if err := v.SetPins([]string{beta, alpha, gamma}); err != nil {
		t.Fatalf("SetPins(add Gamma): %v", err)
	}

	// Unpinning clears PinOrder and compacts remaining orders.
	if err := v.SetPins([]string{beta, gamma}); err != nil {
		t.Fatalf("SetPins(remove Alpha): %v", err)
	}

	reopened, err := loadOrNew(vaultPath, "correct-horse-battery")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	cases := []struct {
		label     string
		wantPin   bool
		wantOrder int
	}{
		{beta, true, 1},
		{gamma, true, 2},
		{alpha, false, 0},
	}

	for _, tc := range cases {
		it, ok := reopened.Get(tc.label)
		if !ok {
			t.Fatalf("missing item %q", tc.label)
		}

		if it.IsPinned() != tc.wantPin || it.PinOrder != tc.wantOrder {
			t.Fatalf("%s: got pinned=%v order=%d, want pinned=%v order=%d",
				tc.label, it.IsPinned(), it.PinOrder, tc.wantPin, tc.wantOrder)
		}
	}
}

func TestStageImportRenumbersImportedPins(t *testing.T) {
	t.Parallel()

	items := map[string]account.Entry{
		"Existing": {
			Issuer:   "Existing",
			Secret:   testSecret,
			Digits:   6,
			Period:   30,
			PinOrder: 2,
		},
	}

	imported := []account.Entry{
		{Issuer: "FavA", Secret: testSecret4, Digits: 6, Period: 30, PinOrder: 1},
		{Issuer: "FavB", Secret: "GEZDGNBVGY3TQOJQ", Digits: 6, Period: 30, PinOrder: 1},
		{Issuer: "Plain", Secret: "KRSXG5CTMVRXEZLU", Digits: 6, Period: 30, PinOrder: 0},
	}

	if _, err := stageImport(items, imported, false); err != nil {
		t.Fatalf("stageImport: %v", err)
	}

	if got := items["Existing"].PinOrder; got != 2 {
		t.Errorf("Existing PinOrder = %d, want 2", got)
	}

	if got := items["FavA"].PinOrder; got != 3 {
		t.Errorf("FavA PinOrder = %d, want 3", got)
	}

	if got := items["FavB"].PinOrder; got != 4 {
		t.Errorf("FavB PinOrder = %d, want 4", got)
	}

	if got := items["Plain"].PinOrder; got != 0 {
		t.Errorf("Plain PinOrder = %d, want 0", got)
	}
}

func TestCompareImport(t *testing.T) {
	v, err := NewVault(filepath.Join(t.TempDir(), "vault.enc"), "test-pass")
	if err != nil {
		t.Fatal(err)
	}

	const (
		reasonNew = "New"
		homeAcct  = "home"
	)

	existing := []account.Entry{
		{Issuer: "Google", Account: homeAcct, Secret: testSecret},
		{Issuer: "AWS", Account: "production", Secret: "MFRGGZDFMZTWQ2LKNNWG23TPOBYXE43U"},
	}
	for i := range existing {
		if err := v.Add(existing[i], false); err != nil {
			t.Fatal(err)
		}
	}

	incoming := []account.Entry{
		{Issuer: "Fastmail", Account: homeAcct, Secret: "KRSXG5CTMVRXEZLUKN2XAZLSKNSWG4TFOQ"},
		{Issuer: "GitLab", Account: "work", Secret: "GEZDGNBVGY3TQOJQ"},
		{Issuer: "Google", Account: homeAcct, Secret: testSecret},
		{Issuer: "AWS", Account: "production", Secret: "NB2W45DFOIZA"},
		{Issuer: "Other", Account: "dup-secret", Secret: testSecret},
	}

	diff, err := v.CompareImport(incoming)
	if err != nil {
		t.Fatalf("CompareImport failed: %v", err)
	}

	if diff.New != 2 || diff.Duplicates != 1 || diff.Conflicts != 2 {
		t.Fatalf("unexpected counts: %+v", diff)
	}

	want := []ImportDiffEntry{
		{Label: "Fastmail:home", Reason: reasonNew, Status: ImportStatusNew},
		{Label: "GitLab:work", Reason: reasonNew, Status: ImportStatusNew},
		{Label: "Google:home", Reason: "Already exists", Status: ImportStatusDuplicate},
		{
			Label:  "AWS:production",
			Reason: "Same label, different secret",
			Status: ImportStatusConflict,
		},
		{
			Label:  "Other:dup-secret",
			Reason: "Same secret as Google:home",
			Status: ImportStatusConflict,
		},
	}

	if len(diff.Entries) != len(want) {
		t.Fatalf("got %d entries, want %d", len(diff.Entries), len(want))
	}

	for i := range want {
		if diff.Entries[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, diff.Entries[i], want[i])
		}
	}

	// Vault must remain unmodified.
	if len(v.List()) != 2 {
		t.Fatalf("expected vault untouched with 2 entries, got %d", len(v.List()))
	}
}

func TestBatchImportMatcher(t *testing.T) {
	t.Parallel()

	const (
		alphaLabel       = "alpha"
		midLabel         = "mid"
		zetaLabel        = "zeta"
		existingLabel    = "existing"
		labelOwnerLabel  = "label-owner"
		secretOwnerLabel = "secret-owner"
	)

	t.Run("duplicate stored secrets resolve to smallest label", func(t *testing.T) {
		t.Parallel()

		v := &Vault{
			Items: map[string]account.Entry{
				zetaLabel:  {Issuer: zetaLabel, Secret: testSecret},
				alphaLabel: {Issuer: alphaLabel, Secret: testSecret},
				midLabel:   {Issuer: midLabel, Secret: testSecret},
			},
		}

		incoming := []account.Entry{
			{Issuer: "unrelated", Secret: testSecret},
		}

		for range 10 {
			diff, err := v.CompareImport(incoming)
			if err != nil {
				t.Fatalf("CompareImport: %v", err)
			}

			if len(diff.Entries) != 1 || diff.Entries[0].Reason != "Same secret as "+alphaLabel {
				t.Fatalf(
					"expected deterministic match against %s, got %+v",
					alphaLabel,
					diff.Entries,
				)
			}

			itemsCopy := map[string]account.Entry{
				zetaLabel:  {Issuer: zetaLabel, Secret: testSecret},
				alphaLabel: {Issuer: alphaLabel, Secret: testSecret},
				midLabel:   {Issuer: midLabel, Secret: testSecret},
			}

			_, err = stageImport(itemsCopy, incoming, false)
			if err == nil || !strings.Contains(err.Error(), alphaLabel) {
				t.Fatalf("expected duplicate secret error citing %s, got %v", alphaLabel, err)
			}
		}
	})

	t.Run("rejected entries do not pollute batch index", func(t *testing.T) {
		t.Parallel()

		v := &Vault{
			Items: map[string]account.Entry{
				existingLabel: {Issuer: existingLabel, Secret: testSecret},
			},
		}

		incoming := []account.Entry{
			{Issuer: existingLabel, Secret: testSecret2}, // conflict: label exists
			{
				Issuer: "fresh",
				Secret: testSecret2,
			}, // new: rejected entry must not claim testSecret2
		}

		diff, err := v.CompareImport(incoming)
		if err != nil {
			t.Fatalf("CompareImport: %v", err)
		}

		if diff.New != 1 || diff.Conflicts != 1 || diff.Duplicates != 0 {
			t.Fatalf("unexpected diff counts: %+v", diff)
		}

		if diff.Entries[1].Status != ImportStatusNew {
			t.Fatalf("expected fresh entry to be new, got %+v", diff.Entries[1])
		}

		itemsCopy := map[string]account.Entry{
			existingLabel: {Issuer: existingLabel, Secret: testSecret},
		}

		res, err := stageImport(itemsCopy, incoming, true)
		if err != nil {
			t.Fatalf("stageImport: %v", err)
		}

		if res.Imported != 1 || res.Duplicates != 1 {
			t.Fatalf("unexpected import result: %+v", res)
		}

		if _, ok := itemsCopy["fresh"]; !ok {
			t.Fatal("expected fresh entry to be imported")
		}
	})

	t.Run("label collision takes precedence over secret collision", func(t *testing.T) {
		t.Parallel()

		v := &Vault{
			Items: map[string]account.Entry{
				labelOwnerLabel:  {Issuer: labelOwnerLabel, Secret: testSecret},
				secretOwnerLabel: {Issuer: secretOwnerLabel, Secret: testSecret2},
			},
		}

		incoming := []account.Entry{
			{Issuer: labelOwnerLabel, Secret: testSecret2},
		}

		diff, err := v.CompareImport(incoming)
		if err != nil {
			t.Fatalf("CompareImport: %v", err)
		}

		if diff.Entries[0].Status != ImportStatusConflict ||
			diff.Entries[0].Reason != "Same label, different secret" {
			t.Fatalf("expected label-first conflict, got %+v", diff.Entries[0])
		}

		itemsCopy := map[string]account.Entry{
			labelOwnerLabel:  {Issuer: labelOwnerLabel, Secret: testSecret},
			secretOwnerLabel: {Issuer: secretOwnerLabel, Secret: testSecret2},
		}

		_, err = stageImport(itemsCopy, incoming, false)
		if err == nil || err.Error() != "TOTP entry 1: duplicate account label" {
			t.Fatalf("expected duplicate account label error, got %v", err)
		}
	})

	t.Run(
		"intra-batch repeats and invalid final entry leave vault and disk unchanged",
		func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "vault.enc")

			v, err := NewVault(path, "pass")
			if err != nil {
				t.Fatal(err)
			}

			if err := v.Add(account.Entry{Issuer: "seed", Secret: testSecret3}, false); err != nil {
				t.Fatal(err)
			}

			// Intra-batch repeat on empty preview.
			res, err := PreviewImport([]account.Entry{
				{Issuer: "dup", Secret: testSecret},
				{Issuer: "dup", Secret: testSecret},
			}, true)
			if err != nil {
				t.Fatalf("PreviewImport: %v", err)
			}

			if res.Imported != 1 || res.Duplicates != 1 {
				t.Fatalf("unexpected preview result: %+v", res)
			}

			// Valid entry followed by invalid final entry must fail atomically.
			_, err = v.Import([]account.Entry{
				{Issuer: "first", Secret: testSecret},
				{Issuer: "bad", Secret: "!!!invalid!!!"},
			}, true)
			if err == nil || !strings.Contains(err.Error(), "TOTP entry 2:") {
				t.Fatalf("expected error on entry 2, got %v", err)
			}

			if len(v.Items) != 1 {
				t.Fatalf("expected in-memory vault unchanged with 1 item, got %d", len(v.Items))
			}

			reopened, err := OpenExisting(path, "pass")
			if err != nil {
				t.Fatal(err)
			}

			if len(reopened.Items) != 1 {
				t.Fatalf(
					"expected on-disk vault unchanged with 1 item, got %d",
					len(reopened.Items),
				)
			}
		},
	)
}

// loadOrNew opens the vault at path, or returns a new unsaved one if it does not exist.
func loadOrNew(path, password string) (*Vault, error) {
	v, err := OpenExisting(path, password)
	if errors.Is(err, os.ErrNotExist) {
		return NewVault(path, password)
	}

	return v, err
}

func TestUpdateLeavesMemoryUnchangedOnSaveFailure(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "vault.enc")

	v, err := NewVault(path, "pass")
	if err != nil {
		t.Fatal(err)
	}

	initial := &account.Entry{
		Issuer:    "GitHub",
		Account:   "work",
		Secret:    testSecret,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}
	if err := v.Add(*initial, false); err != nil {
		t.Fatal(err)
	}

	// Simulate an external change so save fails on every platform (including Windows/root).
	other, err := OpenExisting(path, "pass")
	if err != nil {
		t.Fatal(err)
	}

	if err := other.Add(account.Entry{
		Issuer:    "External",
		Secret:    testSecret2,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}, false); err != nil {
		t.Fatal(err)
	}

	if err := v.Add(account.Entry{
		Issuer:    "New",
		Secret:    testSecret3,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}, false); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("Add: got %v, want ErrVaultChanged", err)
	}

	if err := v.Remove("GitHub:work"); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("Remove: got %v, want ErrVaultChanged", err)
	}

	renamed := v.Items["GitHub:work"]
	renamed.Issuer = "Renamed"

	if _, err := v.Update("GitHub:work", renamed); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("Update: got %v, want ErrVaultChanged", err)
	}

	if err := v.SetPins([]string{"GitHub:work"}); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("SetPins: got %v, want ErrVaultChanged", err)
	}

	if len(v.Items) != 1 {
		t.Fatalf("expected 1 item after failed saves, got %d", len(v.Items))
	}

	got, ok := v.Items["GitHub:work"]
	if !ok || got.Issuer != "GitHub" || got.IsPinned() || got.PinOrder != 0 {
		t.Fatalf("in-memory item was mutated after failed saves: %+v", got)
	}
}

func TestRemoveBatch(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vault.enc")

	v, err := NewVault(path, "pass")
	if err != nil {
		t.Fatal(err)
	}

	const (
		lblOne   = "one"
		lblTwo   = "two"
		lblThree = "three"
	)

	for _, e := range []account.Entry{
		{Issuer: lblOne, Secret: testSecret},
		{Issuer: lblTwo, Secret: testSecret2},
		{Issuer: lblThree, Secret: testSecret3},
	} {
		if err := v.Add(e, false); err != nil {
			t.Fatal(err)
		}
	}

	// Empty selection is a no-op.
	if err := v.RemoveBatch(nil); err != nil {
		t.Fatalf("RemoveBatch(nil): %v", err)
	}

	// Repeated label aborts the whole batch.
	if err := v.RemoveBatch([]string{lblOne, lblOne}); err == nil {
		t.Fatal("expected error for repeated label in RemoveBatch")
	}

	// Missing label aborts the whole batch.
	if err := v.RemoveBatch([]string{lblOne, "missing"}); !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("expected ErrItemNotFound, got %v", err)
	}

	if len(v.Items) != 3 {
		t.Fatalf("expected failed RemoveBatch to leave 3 items, got %d", len(v.Items))
	}

	// Valid batch removes all selected labels in one update.
	if err := v.RemoveBatch([]string{lblOne, lblThree}); err != nil {
		t.Fatalf("RemoveBatch: %v", err)
	}

	reopened, err := OpenExisting(path, "pass")
	if err != nil {
		t.Fatal(err)
	}

	if len(reopened.Items) != 1 {
		t.Fatalf("expected 1 remaining item, got %d", len(reopened.Items))
	}

	if _, ok := reopened.Get(lblTwo); !ok {
		t.Fatalf("expected %s to remain", lblTwo)
	}

	// CheckFresh detects an external modification.
	other, err := OpenExisting(path, "pass")
	if err != nil {
		t.Fatal(err)
	}

	if err := other.Remove(lblTwo); err != nil {
		t.Fatal(err)
	}

	if err := v.CheckFresh(); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("CheckFresh: got %v, want ErrVaultChanged", err)
	}
}
