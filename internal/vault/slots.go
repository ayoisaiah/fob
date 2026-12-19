package vault

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/ayoisaiah/fob/internal/account"
)

// localKeys verifies which credentials in this keychain unlock the current vault.
func (v *Vault) localKeys(kc Keychain) (map[[idLen]byte]string, error) {
	if kc == nil {
		return nil, ErrKeychainUnavailable
	}

	if len(v.dek) != dekLen {
		return nil, errors.New("vault encryption key is not initialized")
	}

	keys := make(map[[idLen]byte]string)

	for i := range v.slots {
		slot := &v.slots[i]
		if slot.Type != SlotTypeKeychain {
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

func (v *Vault) addKeychainSlot(kc Keychain) error {
	if len(v.slots) >= maxSlotCount {
		return errors.New("vault has reached its limit for unlock methods")
	}

	slotID, err := generateID("slot id")
	if err != nil {
		return err
	}

	kek, err := generateRandomBytes(dekLen, "keychain key")
	if err != nil {
		return err
	}
	defer clear(kek)

	nonce, wrapped, err := wrapDEK(v.dek, kek, v.fileID, slotID, SlotTypeKeychain)
	if err != nil {
		return err
	}

	kcAccount := keychainAccount(v.fileID, slotID)
	if err := kc.Set(kcAccount, kek); err != nil {
		return fmt.Errorf("failed to store vault key in keychain: %w", err)
	}

	slot := Slot{
		Type:       SlotTypeKeychain,
		ID:         slotID,
		Nonce:      nonce,
		WrappedDEK: wrapped,
	}

	err = v.update(func(_ map[string]account.Entry, slots *[]Slot) error {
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
	if v.passwordSlotID == nil {
		return false, errors.New(
			"unlock with the current password before disabling keychain unlock",
		)
	}

	keys, err := v.localKeys(kc)
	if err != nil || len(keys) == 0 {
		return false, err
	}

	err = v.update(func(_ map[string]account.Entry, slots *[]Slot) error {
		*slots = slices.DeleteFunc(*slots, func(s Slot) bool {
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
