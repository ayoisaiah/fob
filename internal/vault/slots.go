package vault

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/vaultfile"
)

// localKeys verifies which credentials in this keychain unlock the current vault.
func (v *Vault) localKeys(kc Keychain) (map[[vaultfile.IDLen]byte]string, error) {
	if kc == nil {
		return nil, ErrKeychainUnavailable
	}

	if len(v.dek) != vaultfile.DEKLen {
		return nil, errors.New("vault encryption key is not initialized")
	}

	keys := make(map[[vaultfile.IDLen]byte]string)

	for i := range v.slots {
		slot := &v.slots[i]
		if slot.Type != vaultfile.SlotTypeKeychain {
			continue
		}

		dek, err := keychainDEK(kc, v.fileID, slot)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			return nil, fmt.Errorf("checking keychain credential: %w", err)
		}

		match := bytes.Equal(dek, v.dek)
		clear(dek)

		if !match {
			return nil, ErrUnlockFailed
		}

		keys[slot.ID] = keychainAccount(v.fileID, slot.ID)
	}

	return keys, nil
}

// EnableKeychain adds a credential only if this keychain cannot already unlock the vault.
func (v *Vault) EnableKeychain(kc Keychain) error {
	keys, err := v.localKeys(kc)
	if err != nil || len(keys) > 0 {
		return err
	}

	return v.addKeychainSlot(kc)
}

func createKeychainSlot(
	kc Keychain,
	fileID [vaultfile.IDLen]byte,
	dek []byte,
) (slot vaultfile.Slot, kcAccount string, err error) {
	slotID, err := vaultfile.GenerateID("slot id")
	if err != nil {
		return vaultfile.Slot{}, "", err
	}

	kek, err := vaultfile.GenerateRandomBytes(vaultfile.DEKLen, "keychain key")
	if err != nil {
		return vaultfile.Slot{}, "", err
	}
	defer clear(kek)

	nonce, wrapped, err := vaultfile.WrapDEK(dek, kek, fileID, slotID, vaultfile.SlotTypeKeychain)
	if err != nil {
		return vaultfile.Slot{}, "", err
	}

	kcAccount = keychainAccount(fileID, slotID)
	if err := kc.Set(kcAccount, kek); err != nil {
		// A timed-out command may already have stored the new credential.
		storeErr := fmt.Errorf("failed to store vault key in keychain: %w", err)
		if errors.Is(err, ErrKeychainTimeout) {
			return vaultfile.Slot{}, "", errors.Join(storeErr, deleteKeychainKey(kc, kcAccount))
		}

		return vaultfile.Slot{}, "", storeErr
	}

	got, err := kc.Get(kcAccount)
	if err != nil {
		return vaultfile.Slot{}, "", errors.Join(
			fmt.Errorf("failed to verify vault key in keychain: %w", err),
			deleteKeychainKey(kc, kcAccount),
		)
	}

	match := bytes.Equal(got, kek)
	clear(got)

	if !match {
		return vaultfile.Slot{}, "", errors.Join(
			errors.New("stored keychain credential did not match"),
			deleteKeychainKey(kc, kcAccount),
		)
	}

	return vaultfile.Slot{
		Type:       vaultfile.SlotTypeKeychain,
		ID:         slotID,
		Nonce:      nonce,
		WrappedDEK: wrapped,
	}, kcAccount, nil
}

func (v *Vault) addKeychainSlot(kc Keychain) error {
	if len(v.slots) >= vaultfile.MaxSlotCount {
		return errors.New("vault has reached its limit for unlock methods")
	}

	slot, kcAccount, err := createKeychainSlot(kc, v.fileID, v.dek)
	if err != nil {
		return err
	}

	err = v.update(func(_ map[string]account.Entry, slots *[]vaultfile.Slot) error {
		*slots = append(*slots, slot)
		return nil
	})
	if err != nil {
		return errors.Join(err, deleteKeychainKey(kc, kcAccount))
	}

	return nil
}

// DisableKeychain removes all local credentials in one save. A true result with
// an error means the vault was updated but OS credential cleanup failed.
func (v *Vault) DisableKeychain(kc Keychain) (bool, error) {
	if !v.unlockedWithPassword {
		return false, errors.New(
			"unlock with the current password before disabling keychain unlock",
		)
	}

	keys, err := v.localKeys(kc)
	if err != nil || len(keys) == 0 {
		return false, err
	}

	err = v.update(func(_ map[string]account.Entry, slots *[]vaultfile.Slot) error {
		*slots = slices.DeleteFunc(*slots, func(s vaultfile.Slot) bool {
			_, local := keys[s.ID]
			return local
		})

		return nil
	})
	if err != nil {
		return false, err
	}

	var cleanupErr error
	for _, kcAccount := range keys {
		cleanupErr = errors.Join(cleanupErr, deleteKeychainKey(kc, kcAccount))
	}

	return true, cleanupErr
}

func deleteKeychainKey(kc Keychain, kcAccount string) error {
	if err := kc.Delete(kcAccount); err != nil {
		return fmt.Errorf("keychain cleanup failed: %w. Remove %s manually", err, kcAccount)
	}

	return nil
}
