package vaultfile

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/ayoisaiah/fob/internal/account"
)

// MarshalEncryptedBackup serializes entries into a v3 vault file with a single password slot.
func MarshalEncryptedBackup(entries []account.Entry, password string) ([]byte, error) {
	if password == "" {
		return nil, errBackupPasswordEmpty
	}

	fileID, err := GenerateID("file id")
	if err != nil {
		return nil, err
	}

	dek, err := GenerateRandomBytes(DEKLen, "encryption key")
	if err != nil {
		return nil, err
	}
	defer clear(dek)

	slot, err := NewPasswordSlot(fileID, dek, password, DefaultArgon2Params())
	if err != nil {
		return nil, err
	}

	items := make(map[string]account.Entry, len(entries))
	for i := range entries {
		entry := entries[i]
		if err := entry.Normalize(); err != nil {
			return nil, fmt.Errorf("OTP entry %d: %w", i+1, err)
		}

		label := entry.Label()
		if _, dup := items[label]; dup {
			return nil, fmt.Errorf("OTP entry %d: %w", i+1, errDuplicateAccountLabel)
		}

		items[label] = entry
	}

	snapshot := struct {
		UpdatedAt time.Time                `json:"updated_at"`
		Items     map[string]account.Entry `json:"items"`
	}{
		UpdatedAt: time.Now(),
		Items:     items,
	}

	plaintext, err := json.Marshal(snapshot)
	if err != nil {
		return nil, fmt.Errorf("json marshal error: %w", err)
	}
	defer clear(plaintext)

	header := EncodeHeader(fileID, []Slot{slot})

	return Seal(header, plaintext, dek)
}

// UnmarshalEncryptedBackup decrypts a v3 encrypted backup file using passwordFn.
func UnmarshalEncryptedBackup(
	raw []byte,
	passwordFn func() (string, error),
) ([]account.Entry, error) {
	header, fileID, slots, ciphertext, err := DecodeHeader(raw)
	if err != nil {
		return nil, err
	}

	pwSlot, err := FindPasswordSlot(slots)
	if err != nil {
		return nil, err
	}

	if err := ValidateBackupArgon2Params(pwSlot.KDFParams); err != nil {
		return nil, err
	}

	if passwordFn == nil {
		return nil, errBackupPasswordRequired
	}

	password, err := passwordFn()
	if err != nil {
		return nil, err
	}

	if password == "" {
		return nil, errBackupPasswordEmpty
	}

	kek := DeriveArgon2idKey(password, pwSlot.Salt, pwSlot.KDFParams)
	dek, err := UnwrapDEK(pwSlot, fileID, kek)
	clear(kek)

	if err != nil {
		return nil, ErrUnlockFailed
	}

	defer clear(dek)

	plaintext, err := Open(header, ciphertext, dek)
	if err != nil {
		return nil, ErrUnlockFailed
	}
	defer clear(plaintext)

	var decoded struct {
		UpdatedAt time.Time                `json:"updated_at"`
		Items     map[string]account.Entry `json:"items"`
	}
	if err := json.Unmarshal(plaintext, &decoded); err != nil {
		return nil, ErrCorruptVault.Wrap(err)
	}

	items := make([]account.Entry, 0, len(decoded.Items))
	for _, k := range slices.Sorted(maps.Keys(decoded.Items)) {
		items = append(items, decoded.Items[k])
	}

	if len(items) == 0 {
		return nil, errBackupEmpty
	}

	for i := range items {
		if err := items[i].Normalize(); err != nil {
			return nil, fmt.Errorf("OTP entry %d: %w", i+1, err)
		}
	}

	return items, nil
}
