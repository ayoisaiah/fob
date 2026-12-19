package vault

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"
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

	account := keychainAccount(v.fileID, slotID)
	if err := kc.Set(account, kek); err != nil {
		return fmt.Errorf("failed to store vault key in keychain: %w", err)
	}

	slot := Slot{
		Type:       SlotTypeKeychain,
		ID:         slotID,
		Nonce:      nonce,
		WrappedDEK: wrapped,
	}

	idHex := hex.EncodeToString(slotID[:])
	createdAt := time.Now().UTC()

	oldSlots := slices.Clone(v.slots)
	oldCreated := maps.Clone(v.SlotCreated)

	if v.SlotCreated == nil {
		v.SlotCreated = make(map[string]time.Time)
	}

	v.slots = append(v.slots, slot)
	v.SlotCreated[idHex] = createdAt

	if err := v.Save(); err != nil {
		v.slots = oldSlots
		v.SlotCreated = oldCreated

		return errors.Join(err, deleteKeychainKey(kc, account))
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

	oldSlots, oldCreated := v.slots, v.SlotCreated
	v.SlotCreated = maps.Clone(oldCreated)
	v.slots = slices.DeleteFunc(slices.Clone(oldSlots), func(s Slot) bool {
		_, local := keys[s.ID]
		return local
	})

	for id := range keys {
		delete(v.SlotCreated, hex.EncodeToString(id[:]))
	}

	if err := v.Save(); err != nil {
		v.slots, v.SlotCreated = oldSlots, oldCreated

		return false, err
	}

	var cleanupErr error
	for _, account := range keys {
		cleanupErr = errors.Join(cleanupErr, deleteKeychainKey(kc, account))
	}

	return true, cleanupErr
}

func deleteKeychainKey(kc Keychain, account string) error {
	if err := kc.Delete(account); err != nil {
		return fmt.Errorf("keychain cleanup failed: %w. Remove %s manually", err, account)
	}

	return nil
}
