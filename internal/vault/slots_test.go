//nolint:testpackage // Exercise private header encoding, slot AAD, and KDF validation.
package vault

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/ayoisaiah/fob/internal/account"
)

type memKeychain struct {
	keys map[string][]byte
	mu   sync.Mutex
}

func newMemKeychain() *memKeychain {
	return &memKeychain{keys: make(map[string][]byte)}
}

func (m *memKeychain) Set(kcAccount string, key []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.keys[kcAccount] = bytes.Clone(key)

	return nil
}

func (m *memKeychain) Get(kcAccount string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	k, ok := m.keys[kcAccount]
	if !ok {
		return nil, os.ErrNotExist
	}

	return bytes.Clone(k), nil
}

func (m *memKeychain) Delete(kcAccount string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.keys, kcAccount)

	return nil
}

func (m *memKeychain) snapshot() map[string][]byte {
	m.mu.Lock()
	defer m.mu.Unlock()

	return maps.Clone(m.keys)
}

func TestVault_SlotsOpenAndRemove(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	vaultPath := filepath.Join(dir, "vault.enc")
	kc := newMemKeychain()

	v, err := NewVault(vaultPath, "master-pass")
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	if err := v.Add(account.Entry{
		Issuer:    testIssuer,
		Account:   testAccount,
		Secret:    testSecret,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
	}, false); err != nil {
		t.Fatalf("Add: %v", err)
	}

	if err := v.EnableKeychain(kc); err != nil {
		t.Fatal(err)
	}

	// Opening with either slot works.
	byPass, err := OpenExisting(vaultPath, "master-pass")
	if err != nil {
		t.Fatalf("OpenExisting by password: %v", err)
	}

	if _, ok := byPass.Get("github:work"); !ok {
		t.Fatal("missing item when opened by password")
	}

	byKC, err := OpenWithKeychain(vaultPath, kc)
	if err != nil {
		t.Fatalf("OpenWithKeychain: %v", err)
	}

	if _, ok := byKC.Get("github:work"); !ok {
		t.Fatal("missing item when opened by keychain")
	}

	// Wrong password fails.
	if _, err := OpenExisting(vaultPath, "wrong-pass"); !errors.Is(err, ErrUnlockFailed) {
		t.Fatalf("expected ErrUnlockFailed for wrong password, got %v", err)
	}

	// Changing the password keeps the keychain slot working and invalidates old password.
	res, err := byPass.ChangePassword("new-master-pass", kc)
	if err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}

	if !res.KeychainKept || res.RemovedSlots != 0 || res.Warning != nil {
		t.Fatalf("unexpected PasswordChangeResult: %+v", res)
	}

	if _, err := OpenExisting(vaultPath, "master-pass"); !errors.Is(err, ErrUnlockFailed) {
		t.Fatalf("old password should fail after ChangePassword, got %v", err)
	}

	if _, err := OpenExisting(vaultPath, "new-master-pass"); err != nil {
		t.Fatalf("new password should succeed: %v", err)
	}

	reopenedKC, err := OpenWithKeychain(vaultPath, kc)
	if err != nil {
		t.Fatalf("keychain slot should still unlock after ChangePassword: %v", err)
	}

	// Remove keychain slot; password still opens, keychain no longer opens.
	if changed, err := reopenedKC.DisableKeychain(kc); err == nil || changed {
		t.Fatal("keychain unlock alone must not authorize disabling the keychain")
	}

	if changed, err := byPass.DisableKeychain(kc); err != nil || !changed {
		t.Fatalf("DisableKeychain: changed=%t, err=%v", changed, err)
	}

	if _, err := OpenWithKeychain(vaultPath, kc); !errors.Is(err, ErrKeychainDisabled) {
		t.Fatalf("expected ErrKeychainDisabled after keychain slot removal, got %v", err)
	}

	if len(kc.snapshot()) != 0 {
		t.Fatalf("expected keychain entry to be deleted, got %d entries", len(kc.snapshot()))
	}

	if _, err := OpenExisting(vaultPath, "new-master-pass"); err != nil {
		t.Fatalf("password slot should still unlock after keychain removal: %v", err)
	}
}

func TestVault_SwappedSlotRejected(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	pathA := filepath.Join(dir, "a.enc")
	pathB := filepath.Join(dir, "b.enc")

	vA, err := NewVault(pathA, "pass-a")
	if err != nil {
		t.Fatal(err)
	}

	if err := vA.save(vA.Items, vA.slots, vA.dek); err != nil {
		t.Fatal(err)
	}

	vB, err := NewVault(pathB, "pass-b")
	if err != nil {
		t.Fatal(err)
	}

	if err := vB.save(vB.Items, vB.slots, vB.dek); err != nil {
		t.Fatal(err)
	}

	rawA, err := os.ReadFile(pathA)
	if err != nil {
		t.Fatal(err)
	}

	rawB, err := os.ReadFile(pathB)
	if err != nil {
		t.Fatal(err)
	}

	_, fileIDA, slotsA, payloadA, err := decodeHeader(rawA)
	if err != nil {
		t.Fatal(err)
	}

	_, _, slotsB, _, err := decodeHeader(rawB) //nolint:dogsled // Only slots are needed.
	if err != nil {
		t.Fatal(err)
	}

	// Build a file with vault A's header/payload and vault B's password slot swapped in.
	swappedHeader := encodeHeader(fileIDA, append(slotsA, slotsB[0]))
	swappedPath := filepath.Join(dir, "swapped.enc")

	// Even if we also re-encrypt payload with A's DEK under the new header AAD,
	// slot B's AAD binds it to file_id_B, so unlocking with pass-b MUST fail.
	ciphertext, err := encrypt(
		mustMarshalJSON(t, vA),
		vA.dek,
		swappedHeader,
	)
	if err != nil {
		t.Fatal(err)
	}

	swappedRaw := append(bytes.Clone(swappedHeader), ciphertext...)
	if err := os.WriteFile(swappedPath, swappedRaw, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := OpenExisting(swappedPath, "pass-b"); !errors.Is(err, ErrCorruptVault) {
		t.Fatalf("multiple password slots should be rejected as corrupt: got %v", err)
	}

	// Replacing slot A directly with slot B and keeping payload A must also fail.
	replacedHeader := encodeHeader(fileIDA, slotsB)
	replacedPath := filepath.Join(dir, "replaced.enc")

	if err := os.WriteFile(
		replacedPath,
		append(bytes.Clone(replacedHeader), payloadA...),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := OpenExisting(replacedPath, "pass-b"); !errors.Is(err, ErrUnlockFailed) {
		t.Fatalf("replaced slot from vault B opened vault A: got %v", err)
	}
}

func TestVault_NoVersionFieldInJSON(t *testing.T) {
	t.Parallel()

	v, err := NewVault(filepath.Join(t.TempDir(), "vault.enc"), "pass")
	if err != nil {
		t.Fatal(err)
	}

	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}

	if _, exists := decoded["version"]; exists {
		t.Fatal("expected JSON payload not to contain a version field")
	}
}

func TestVault_EncryptedBackupRoundTrip(t *testing.T) {
	t.Parallel()

	entries := []account.Entry{
		{
			Issuer:    testIssuer,
			Account:   testAccount,
			Secret:    testSecret,
			Digits:    6,
			Period:    30,
			Algorithm: account.AlgoSHA1,
		},
	}

	raw, err := MarshalEncryptedBackup(entries, "backup-secret")
	if err != nil {
		t.Fatalf("MarshalEncryptedBackup: %v", err)
	}

	if !bytes.HasPrefix(raw, []byte(vaultMagic)) || raw[4] != vaultFileVersion {
		t.Fatal("expected encrypted backup to use FOBV v3 format")
	}

	_, _, slots, _, err := decodeHeader(raw) //nolint:dogsled // Only slots are needed.
	if err != nil {
		t.Fatalf("decodeHeader: %v", err)
	}

	if len(slots) != 1 || slots[0].Type != SlotTypePassword {
		t.Fatalf("expected single password slot, got %+v", slots)
	}

	got, _, err := UnmarshalEncryptedBackup(raw, func() (string, error) {
		return "backup-secret", nil
	})
	if err != nil {
		t.Fatalf("UnmarshalEncryptedBackup: %v", err)
	}

	if len(got) != 1 || got[0].Issuer != testIssuer || got[0].Secret != testSecret {
		t.Fatalf("unexpected imported entries: %+v", got)
	}

	if _, _, err := UnmarshalEncryptedBackup(raw, func() (string, error) {
		return "wrong-backup-secret", nil
	}); !errors.Is(err, ErrUnlockFailed) {
		t.Fatalf("expected ErrUnlockFailed for wrong backup password, got %v", err)
	}
}

func mustMarshalJSON(t *testing.T, v any) []byte {
	t.Helper()

	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	return data
}

func FuzzDecodeHeader(f *testing.F) {
	// Seed with empty, invalid magic, unsupported versions, valid v3 password slot,
	// valid v3 keychain slot, and malicious KDF parameters.
	salt := bytes.Repeat([]byte{0x11}, defaultSaltLen)
	nonce := bytes.Repeat([]byte{0x22}, gcmNonceLen)
	wrapped := bytes.Repeat([]byte{0x33}, wrappedDEKLen)
	payload := bytes.Repeat([]byte{0x44}, gcmNonceLen+gcmTagLen)

	var fileID, slotID [idLen]byte

	fileID[0] = 0xAA
	slotID[0] = 0xBB

	validPass := append(encodeHeader(fileID, []Slot{{
		Type:       SlotTypePassword,
		ID:         slotID,
		KDFParams:  defaultArgon2Params(),
		Salt:       salt,
		Nonce:      nonce,
		WrappedDEK: wrapped,
	}}), payload...)

	validKC := append(encodeHeader(fileID, []Slot{{
		Type:       SlotTypeKeychain,
		ID:         slotID,
		Nonce:      nonce,
		WrappedDEK: wrapped,
	}}), payload...)

	maliciousKDF := bytes.Clone(validPass)
	maliciousKDF[headerPrefixSize+1+idLen+5] = 0xFF // huge memory

	f.Add([]byte{})
	f.Add([]byte("NOTFOB"))
	f.Add([]byte("FOBV\x02"))
	f.Add([]byte("FOBV\x04"))
	f.Add(validPass)
	f.Add(validKC)
	f.Add(maliciousKDF)

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, slots, _, err := decodeHeader(data)
		if err != nil {
			return
		}

		for _, s := range slots {
			if s.Type == SlotTypePassword {
				if err := validateArgon2Params(s.KDFParams); err != nil {
					t.Fatalf(
						"decodeHeader accepted out-of-bounds KDF params %+v: %v",
						s.KDFParams,
						err,
					)
				}
			}
		}
	})
}

func TestKeychainSlotLimit(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vault.enc")

	v, err := NewVault(path, "master-pass")
	if err != nil {
		t.Fatal(err)
	}

	kc := newMemKeychain()
	for len(v.slots) < maxSlotCount {
		if err := v.addKeychainSlot(kc); err != nil {
			t.Fatal(err)
		}
	}

	revision := v.revision
	if err := v.addKeychainSlot(kc); err == nil {
		t.Fatal("added a slot beyond the header limit")
	}

	if len(kc.snapshot()) != maxSlotCount-1 || len(v.slots) != maxSlotCount ||
		v.revision != revision {
		t.Fatal("rejected slot changed the vault or keychain")
	}

	if _, err := OpenExisting(path, "master-pass"); err != nil {
		t.Fatal(err)
	}
}

func TestRejectMultiplePasswordSlots(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vault.enc")

	v, err := NewVault(path, "first")
	if err != nil {
		t.Fatal(err)
	}

	second, err := newPasswordSlot(v.fileID, v.dek, "second", defaultArgon2Params())
	if err != nil {
		t.Fatal(err)
	}

	v.slots = append(v.slots, second)
	if err := v.save(v.Items, v.slots, v.dek); err != nil {
		t.Fatal(err)
	}

	if _, err := OpenExisting(path, "first"); !errors.Is(err, ErrCorruptVault) {
		t.Fatalf("expected ErrCorruptVault for multiple password slots, got %v", err)
	}
}

func TestEncryptedBackupValidation(t *testing.T) {
	t.Parallel()

	v, err := NewVault("", "backup-secret")
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		item  account.Entry
		valid bool
	}{
		{"empty label", account.Entry{Issuer: " "}, false},
		{"control character", account.Entry{Issuer: "a\nb"}, false},
		{"algorithm", account.Entry{Issuer: testIssuer, Algorithm: "unknown"}, false},
		{"normalized", account.Entry{Issuer: " " + testIssuer + " ", Secret: "JBSWY3DPEHPK3PXP", Algorithm: "sha-256"}, true},
	} {
		v.Items[testIssuer] = tc.item

		raw, err := v.seal(v.Items, v.slots, v.dek, v.UpdatedAt)
		if err != nil {
			t.Fatal(err)
		}

		got, skipped, err := UnmarshalEncryptedBackup(
			raw,
			func() (string, error) { return "backup-secret", nil },
		)
		if (err == nil) != tc.valid {
			t.Fatalf("%s: unexpected validation result: %v", tc.name, err)
		}

		if tc.valid &&
			(len(got) != 1 || skipped != 0 || got[0].Issuer != testIssuer || got[0].Algorithm != account.AlgoSHA256) {
			t.Fatal("expected one normalized TOTP entry")
		}
	}
}

func TestDisableKeychainPreservesOtherDevices(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vault.enc")

	v, err := NewVault(path, "master-pass")
	if err != nil {
		t.Fatal(err)
	}

	local, other := newMemKeychain(), newMemKeychain()
	if err := v.EnableKeychain(other); err != nil {
		t.Fatal(err)
	}

	if err := v.EnableKeychain(local); err != nil {
		t.Fatal(err)
	}

	// Earlier versions allowed multiple credentials in the same keychain.
	if err := v.addKeychainSlot(local); err != nil {
		t.Fatal(err)
	}

	if changed, err := v.DisableKeychain(local); err != nil || !changed {
		t.Fatalf("disable: changed=%t, err=%v", changed, err)
	}

	if len(local.snapshot()) != 0 || len(v.slots) != 2 {
		t.Fatal("expected only the password and the other device's credential to remain")
	}

	if changed, err := v.DisableKeychain(local); err != nil || changed {
		t.Fatalf("repeat disable: changed=%t, err=%v", changed, err)
	}

	if _, err := OpenWithKeychain(path, other); err != nil {
		t.Fatalf("other keychain should still work: %v", err)
	}
}

type dropWriteKeychain struct {
	returnVal []byte
	deleted   []string
}

func (d *dropWriteKeychain) Set(string, []byte) error { return nil }
func (d *dropWriteKeychain) Get(string) ([]byte, error) {
	if d.returnVal != nil {
		return bytes.Clone(d.returnVal), nil
	}

	return nil, os.ErrNotExist
}

func (d *dropWriteKeychain) Delete(acct string) error {
	d.deleted = append(d.deleted, acct)
	return nil
}

func TestAddKeychainSlotVerifiesReadBack(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		returnVal []byte
	}{
		{name: "missing after set"},
		{name: "mismatch after set", returnVal: bytes.Repeat([]byte{0xaa}, dekLen)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "vault.enc")

			v, err := NewVault(path, "pass")
			if err != nil {
				t.Fatal(err)
			}

			kc := &dropWriteKeychain{returnVal: tc.returnVal}
			if err := v.EnableKeychain(kc); err == nil {
				t.Fatal("expected error when keychain read-back fails")
			}

			for _, s := range v.slots {
				if s.Type == SlotTypeKeychain {
					t.Fatal("keychain slot should not be written when read-back fails")
				}
			}

			if len(kc.deleted) != 1 {
				t.Fatalf("expected failed credential to be deleted, got %v", kc.deleted)
			}
		})
	}
}

type countingTimeoutKeychain struct {
	calls int
}

func (c *countingTimeoutKeychain) Set(string, []byte) error { return ErrKeychainTimeout }
func (c *countingTimeoutKeychain) Get(string) ([]byte, error) {
	c.calls++
	return nil, ErrKeychainTimeout
}
func (c *countingTimeoutKeychain) Delete(string) error { return ErrKeychainTimeout }

func TestUnwrapKeychainDEKStopsOnTimeout(t *testing.T) {
	t.Parallel()

	var fileID [idLen]byte

	slots := []Slot{
		{Type: SlotTypeKeychain, ID: [idLen]byte{1}},
		{Type: SlotTypeKeychain, ID: [idLen]byte{2}},
	}

	kc := &countingTimeoutKeychain{}
	if _, err := unwrapKeychainDEK(kc, fileID, slots); !errors.Is(err, ErrKeychainTimeout) {
		t.Fatalf("expected ErrKeychainTimeout, got %v", err)
	}

	if kc.calls != 1 {
		t.Fatalf("expected timeout to stop trying other slots, got %d calls", kc.calls)
	}
}
