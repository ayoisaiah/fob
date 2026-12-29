//nolint:testpackage // Verify DEK rotation, slot replacement, and rollback on ChangePassword.
package vault

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/vaultfile"
)

type panicKeychain struct{}

func (panicKeychain) Set(string, []byte) error { panic("keychain should not be touched") }
func (panicKeychain) Get(string) ([]byte, error) {
	panic("keychain should not be touched")
}
func (panicKeychain) Delete(string) error { panic("keychain should not be touched") }

func TestChangePasswordRotatesDEKAndSlots(t *testing.T) {
	t.Parallel()

	vaultPath := filepath.Join(t.TempDir(), "vault.enc")
	local := newMemKeychain()
	other := newMemKeychain()

	v, err := NewVault(vaultPath, "old-pass")
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	entry := account.Entry{
		Issuer:    testIssuer,
		Account:   testAccount,
		Secret:    testSecret,
		Digits:    6,
		Period:    30,
		Algorithm: account.AlgoSHA1,
		PinOrder:  1,
	}
	if err := v.Add(entry, false); err != nil {
		t.Fatalf("Add: %v", err)
	}

	if err := v.EnableKeychain(local); err != nil {
		t.Fatalf("EnableKeychain(local): %v", err)
	}

	if err := v.EnableKeychain(other); err != nil {
		t.Fatalf("EnableKeychain(other): %v", err)
	}

	// Open a second handle before changing the password.
	second, err := OpenExisting(vaultPath, "old-pass")
	if err != nil {
		t.Fatalf("OpenExisting second: %v", err)
	}

	oldDEK := bytes.Clone(v.dek)
	oldLocalCreds := local.snapshot()

	// Change to a new password.
	res, err := v.ChangePassword("new-pass", local)
	if err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}

	if !res.KeychainKept || res.RemovedSlots != 1 || res.Warning != nil {
		t.Fatalf("unexpected result: %+v", res)
	}

	if bytes.Equal(v.dek, oldDEK) {
		t.Fatal("data key was not rotated")
	}

	// Data key from the old file must not decrypt the new file.
	newRaw, err := os.ReadFile(vaultPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	header, _, _, ciphertext, err := vaultfile.DecodeHeader(newRaw)
	if err != nil {
		t.Fatalf("DecodeHeader: %v", err)
	}

	if _, err := vaultfile.Open(header, ciphertext, oldDEK); err == nil {
		t.Fatal("old data key decrypted the new vault file")
	}

	// Old password fails, new password opens with accounts and pins intact.
	if _, err := OpenExisting(vaultPath, "old-pass"); !errors.Is(err, ErrUnlockFailed) {
		t.Fatalf("expected ErrUnlockFailed for old password, got %v", err)
	}

	reopened, err := OpenExisting(vaultPath, "new-pass")
	if err != nil {
		t.Fatalf("OpenExisting new password: %v", err)
	}

	got, ok := reopened.Get("github:work")
	if !ok || got.Secret != testSecret || got.PinOrder != 1 {
		t.Fatalf("account or pin lost: ok=%v got=%+v", ok, got)
	}

	// Old local keychain credential was replaced and deleted.
	newLocalCreds := local.snapshot()
	if len(newLocalCreds) != 1 {
		t.Fatalf("expected 1 local credential, got %d", len(newLocalCreds))
	}

	for oldAcct := range oldLocalCreds {
		if _, stillThere := newLocalCreds[oldAcct]; stillThere {
			t.Fatalf("old local credential %s was reused instead of replaced", oldAcct)
		}
	}

	// This machine's keychain still opens the vault; the other machine's does not.
	if _, err := OpenWithKeychain(vaultPath, local); err != nil {
		t.Fatalf("local keychain should still open vault: %v", err)
	}

	if _, err := OpenWithKeychain(vaultPath, other); !errors.Is(err, ErrKeychainDisabled) {
		t.Fatalf("other keychain should be disabled, got %v", err)
	}

	// A second open fob gets ErrVaultChanged when it next saves.
	if err := second.SetPins(nil); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("expected ErrVaultChanged on second handle, got %v", err)
	}

	// Choosing the same password again still rotates the DEK and replaces the slot.
	prevDEK := bytes.Clone(reopened.dek)
	prevCreds := local.snapshot()

	res, err = reopened.ChangePassword("new-pass", local)
	if err != nil {
		t.Fatalf("ChangePassword same password: %v", err)
	}

	if !res.KeychainKept || res.RemovedSlots != 0 {
		t.Fatalf("unexpected same-password result: %+v", res)
	}

	if bytes.Equal(reopened.dek, prevDEK) {
		t.Fatal("same password did not rotate data key")
	}

	for oldAcct := range prevCreds {
		if _, stillThere := local.snapshot()[oldAcct]; stillThere {
			t.Fatalf("same password reused keychain credential %s", oldAcct)
		}
	}

	// Reject empty password and locked-vault changes without touching disk.
	if _, err := reopened.ChangePassword("", nil); err == nil {
		t.Fatal("expected error for empty password")
	}

	reopened.Lock()

	if _, err := reopened.ChangePassword("fourth-password", nil); err == nil {
		t.Fatal("expected error calling ChangePassword on locked vault")
	}

	stillIntact, err := OpenExisting(vaultPath, "new-pass")
	if err != nil {
		t.Fatalf("OpenExisting after locked ChangePassword: %v", err)
	}

	if _, ok := stillIntact.Get("github:work"); !ok {
		t.Fatal("locked ChangePassword erased vault accounts on disk")
	}
}

func TestChangePasswordNoKeychainSlotsNeverTouchesKeychain(t *testing.T) {
	t.Parallel()

	vaultPath := filepath.Join(t.TempDir(), "vault.enc")

	v, err := NewVault(vaultPath, "pass1")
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

	res, err := v.ChangePassword("pass2", panicKeychain{})
	if err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}

	if res.KeychainKept || res.RemovedSlots != 0 || res.Warning != nil {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestChangePasswordUnreachableKeychainStillChangesPassword(t *testing.T) {
	t.Parallel()

	vaultPath := filepath.Join(t.TempDir(), "vault.enc")
	kc := newMemKeychain()

	v, err := NewVault(vaultPath, "old-pass")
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
		t.Fatalf("EnableKeychain: %v", err)
	}

	res, err := v.ChangePassword("new-pass", failingKeychain{err: ErrKeychainUnavailable})
	if err != nil {
		t.Fatalf("ChangePassword should succeed when keychain unreachable: %v", err)
	}

	if res.KeychainKept || res.RemovedSlots != 1 || res.Warning == nil {
		t.Fatalf("unexpected result: %+v", res)
	}

	if _, err := OpenExisting(vaultPath, "new-pass"); err != nil {
		t.Fatalf("new password should open vault: %v", err)
	}

	if _, err := OpenWithKeychain(vaultPath, kc); !errors.Is(err, ErrKeychainDisabled) {
		t.Fatalf("expected keychain slot to be removed, got %v", err)
	}
}

func TestChangePasswordFailedSaveRollsBack(t *testing.T) {
	t.Parallel()

	vaultPath := filepath.Join(t.TempDir(), "vault.enc")
	kc := newMemKeychain()

	v, err := NewVault(vaultPath, "old-pass")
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
		t.Fatalf("EnableKeychain: %v", err)
	}

	beforeDEK := bytes.Clone(v.dek)
	beforeSlots := slices.Clone(v.slots)
	beforeKC := kc.snapshot()

	// Modify vault on disk via another handle so the save fails with ErrVaultChanged.
	other, err := OpenExisting(vaultPath, "old-pass")
	if err != nil {
		t.Fatalf("OpenExisting other: %v", err)
	}

	if err := other.Remove("github:work"); err != nil {
		t.Fatalf("other.Remove: %v", err)
	}

	diskAfterOther, err := os.ReadFile(vaultPath)
	if err != nil {
		t.Fatalf("ReadFile after other: %v", err)
	}

	if _, err := v.ChangePassword("new-pass", kc); !errors.Is(err, ErrVaultChanged) {
		t.Fatalf("expected ErrVaultChanged, got %v", err)
	}

	// File is unchanged from before the failed ChangePassword.
	diskNow, err := os.ReadFile(vaultPath)
	if err != nil {
		t.Fatalf("ReadFile now: %v", err)
	}

	if !bytes.Equal(diskNow, diskAfterOther) {
		t.Fatal("failed ChangePassword modified vault file")
	}

	// In-memory state is unchanged.
	if !bytes.Equal(v.dek, beforeDEK) {
		t.Fatal("failed ChangePassword modified in-memory DEK")
	}

	if len(v.slots) != len(beforeSlots) {
		t.Fatal("failed ChangePassword modified in-memory slots")
	}

	// Keychain has the original credential and not the newly created one.
	if !maps.EqualFunc(kc.snapshot(), beforeKC, bytes.Equal) {
		t.Fatalf(
			"failed ChangePassword left keychain modified: before=%v after=%v",
			beforeKC,
			kc.snapshot(),
		)
	}
}

type interruptedKeychain struct {
	deleteErr error
	*memKeychain
	afterWrite bool
}

func (k interruptedKeychain) Set(name string, key []byte) error {
	if k.afterWrite {
		if err := k.memKeychain.Set(name, key); err != nil {
			return err
		}
	}

	return ErrKeychainTimeout
}

func (k interruptedKeychain) Delete(name string) error {
	if k.deleteErr != nil {
		return k.deleteErr
	}

	return k.memKeychain.Delete(name)
}

func TestPasswordChangeInterruptedKeychainWrite(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		afterWrite bool
	}{{"before write", false}, {"after write", true}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "vault.enc")

			v, err := NewVault(path, "old-pass")
			if err != nil {
				t.Fatal(err)
			}
			defer v.Lock()

			kc := newMemKeychain()
			if err := v.EnableKeychain(kc); err != nil {
				t.Fatal(err)
			}

			res, err := v.ChangePassword(
				"new-pass",
				interruptedKeychain{memKeychain: kc, afterWrite: tc.afterWrite},
			)
			if err != nil {
				t.Fatal(err)
			}

			if res.KeychainKept || res.RemovedSlots != 1 ||
				!errors.Is(res.Warning, ErrKeychainTimeout) {
				t.Fatalf("unexpected result: %+v", res)
			}

			if n := len(kc.snapshot()); n != 0 {
				t.Fatalf("%d credentials left after rotation", n)
			}

			reopened, err := OpenExisting(path, "new-pass")
			if err != nil {
				t.Fatal(err)
			}

			reopened.Lock()
		})
	}
}

func TestInterruptedWriteReportsCleanupFailure(t *testing.T) {
	t.Parallel()

	kc := interruptedKeychain{
		memKeychain: newMemKeychain(),
		afterWrite:  true,
		deleteErr:   os.ErrPermission,
	}

	_, _, err := createKeychainSlot(kc, [vaultfile.IDLen]byte{}, make([]byte, vaultfile.DEKLen))
	if !errors.Is(err, ErrKeychainTimeout) || !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected write and cleanup errors, got %v", err)
	}
}
