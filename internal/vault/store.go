package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/cryptox"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vaultfile"
)

const (
	vaultMagic       = vaultfile.VaultMagic
	vaultFileVersion = vaultfile.VaultFileVersion
	idLen            = vaultfile.IDLen
	dekLen           = vaultfile.DEKLen
	gcmNonceLen      = vaultfile.GCMNonceLen
	gcmTagLen        = vaultfile.GCMTagLen
	wrappedDEKLen    = vaultfile.WrappedDEKLen
	headerPrefixSize = vaultfile.HeaderPrefixSize
	maxSlotCount     = vaultfile.MaxSlotCount
	passwordKDFSize  = vaultfile.PasswordKDFSize
)

var (
	ErrVaultChanged = errors.New(
		"vault changed on disk by another process; close and reopen fob (or re-run the command) and retry",
	)
	ErrVaultBusy    = errors.New("vault is busy")
	ErrCorruptVault = vaultfile.ErrCorruptVault
	ErrUnlockFailed = vaultfile.ErrUnlockFailed
	ErrNotFobVault  = vaultfile.ErrNotFobVault
)

// update applies fn to copies of Items and slots and commits them only after a successful save.
func (v *Vault) update(fn func(items map[string]account.Entry, slots *[]Slot) error) error {
	items, slots := maps.Clone(v.Items), slices.Clone(v.slots)
	if items == nil {
		items = make(map[string]account.Entry)
	}

	if err := fn(items, &slots); err != nil {
		return err
	}

	if err := v.save(items, slots, v.dek); err != nil {
		return err
	}

	v.Items, v.slots = items, slots

	return nil
}

// save encrypts and writes items and slots to disk atomically under a file lock using dek.
func (v *Vault) save(items map[string]account.Entry, slots []Slot, dek []byte) error {
	const vaultDirMode = 0o700

	dir := filepath.Dir(v.filePath)
	if err := os.MkdirAll(dir, vaultDirMode); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	unlock, err := acquireFileLock(v.filePath + ".lock")
	if err != nil {
		return err
	}
	defer unlock()

	// Compare under the same lock as the rename, including first creation.
	if err := v.checkRevision(); err != nil {
		return err
	}

	now := time.Now()

	payload, err := v.seal(items, slots, dek, now)
	if err != nil {
		return err
	}

	tmpFile, err := os.CreateTemp(dir, "fob-save-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}

	tmpName := tmpFile.Name()
	defer func() { _ = os.Remove(tmpName) }()

	if _, err := tmpFile.Write(payload); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("failed to write data: %w", err)
	}

	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("failed to sync data: %w", err)
	}

	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	if err := os.Rename(tmpName, v.filePath); err != nil {
		return fmt.Errorf("failed to rename file: %w", err)
	}

	v.revision = sha256.Sum256(payload)
	v.UpdatedAt = now

	return nil
}

// CheckFresh verifies that the vault file on disk matches the revision this
// handle loaded or last saved, without modifying the file.
func (v *Vault) CheckFresh() error {
	unlock, err := acquireFileLock(v.filePath + ".lock")
	if err != nil {
		return err
	}
	defer unlock()

	return v.checkRevision()
}

func (v *Vault) checkRevision() error {
	current, err := os.ReadFile(v.filePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to check vault revision: %w", err)
	}

	var revision [sha256.Size]byte
	if err == nil {
		revision = sha256.Sum256(current)
	}

	if revision != v.revision {
		return ErrVaultChanged
	}

	return nil
}

func (v *Vault) seal(
	items map[string]account.Entry,
	slots []Slot,
	dek []byte,
	updatedAt time.Time,
) ([]byte, error) {
	if len(dek) != dekLen || len(slots) == 0 {
		return nil, errors.New("vault encryption key is not initialized")
	}

	snapshot := struct {
		UpdatedAt time.Time                `json:"updated_at"`
		Items     map[string]account.Entry `json:"items"`
	}{
		UpdatedAt: updatedAt,
		Items:     items,
	}

	plaintext, err := json.Marshal(snapshot)
	if err != nil {
		return nil, fmt.Errorf("json marshal error: %w", err)
	}
	defer clear(plaintext)

	header := encodeHeader(v.fileID, slots)

	out, err := vaultfile.Seal(header, plaintext, dek)
	if err != nil {
		return nil, fmt.Errorf("encryption error: %w", err)
	}

	return out, nil
}

// OpenExisting unlocks a saved v3 vault with a password slot without creating a new one.
func OpenExisting(path, password string) (*Vault, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read vault file: %w", err)
	}

	return openBytesWithPassword(path, raw, password)
}

// KeychainEnabled reports whether kc holds a valid key for any keychain slot
// in the vault at path, without decrypting the vault payload.
func KeychainEnabled(path string, kc Keychain) (bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("failed to read vault file: %w", err)
	}

	_, fileID, slots, _, err := decodeHeader(raw)
	if err != nil {
		return false, err
	}

	dek, err := unwrapKeychainDEK(kc, fileID, slots)
	if errors.Is(err, ErrKeychainDisabled) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	clear(dek)

	return true, nil
}

// OpenWithKeychain unlocks a saved v3 vault using a keychain slot.
func OpenWithKeychain(path string, kc Keychain) (*Vault, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read vault file: %w", err)
	}

	header, fileID, slots, ciphertext, err := decodeHeader(raw)
	if err != nil {
		return nil, err
	}

	dek, err := unwrapKeychainDEK(kc, fileID, slots)
	if err != nil {
		return nil, err
	}

	return openWithDEK(path, raw, header, fileID, slots, ciphertext, dek)
}

func unwrapKeychainDEK(kc Keychain, fileID [idLen]byte, slots []Slot) ([]byte, error) {
	if kc == nil {
		return nil, ErrKeychainUnavailable
	}

	var lookupErr error

	for i := range slots {
		if slots[i].Type != SlotTypeKeychain {
			continue
		}

		dek, err := keychainDEK(kc, fileID, &slots[i])
		if errors.Is(err, os.ErrNotExist) {
			continue
		}

		if err != nil {
			if errors.Is(err, ErrKeychainTimeout) {
				return nil, err
			}

			lookupErr = err

			continue
		}

		return dek, nil
	}

	if lookupErr != nil {
		return nil, lookupErr
	}

	return nil, ErrKeychainDisabled
}

func keychainDEK(kc Keychain, fileID [idLen]byte, slot *Slot) ([]byte, error) {
	kek, err := kc.Get(keychainAccount(fileID, slot.ID))
	if err != nil {
		return nil, err
	}
	defer clear(kek)

	if len(kek) != dekLen {
		return nil, errors.New("invalid key length in keychain")
	}

	return unwrapDEK(slot, fileID, kek)
}

// MarshalEncryptedBackup serializes entries into a v3 vault file with a single password slot.
func MarshalEncryptedBackup(entries []account.Entry, password string) ([]byte, error) {
	return vaultfile.MarshalEncryptedBackup(entries, password)
}

// UnmarshalEncryptedBackup decrypts a v3 encrypted backup file using passwordFn.
func UnmarshalEncryptedBackup(
	raw []byte,
	passwordFn func() (string, error),
) ([]account.Entry, int, error) {
	entries, err := vaultfile.UnmarshalEncryptedBackup(raw, passwordFn)
	return entries, 0, err
}

func openBytesWithPassword(path string, raw []byte, password string) (*Vault, error) {
	header, fileID, slots, ciphertext, err := decodeHeader(raw)
	if err != nil {
		return nil, err
	}

	slot, err := findPasswordSlot(slots)
	if err != nil {
		return nil, err
	}

	kek := deriveArgon2idKey(password, slot.Salt, slot.KDFParams)
	dek, err := unwrapDEK(slot, fileID, kek)
	clear(kek)

	if err != nil {
		return nil, ErrUnlockFailed
	}

	v, err := openWithDEK(path, raw, header, fileID, slots, ciphertext, dek)
	if err != nil {
		return nil, err
	}

	v.unlockedWithPassword = true

	return v, nil
}

func openWithDEK(
	path string,
	raw, header []byte,
	fileID [idLen]byte,
	slots []Slot,
	ciphertext, dek []byte,
) (*Vault, error) {
	plaintext, err := vaultfile.Open(header, ciphertext, dek)
	if err != nil {
		clear(dek)
		return nil, ErrUnlockFailed
	}
	defer clear(plaintext)

	var decoded struct {
		UpdatedAt time.Time                `json:"updated_at"`
		Items     map[string]account.Entry `json:"items"`
	}
	if err := json.Unmarshal(plaintext, &decoded); err != nil {
		clear(dek)
		return nil, fmt.Errorf("%w: %w", ErrCorruptVault, err)
	}

	if decoded.Items == nil {
		decoded.Items = make(map[string]account.Entry)
	}

	for label := range decoded.Items {
		entry := decoded.Items[label]
		if entry.EffectiveType() != account.TypeYandex {
			continue
		}

		if shortened := otp.ShortenYandexSecret(entry.Secret); shortened != entry.Secret {
			entry.Secret = shortened
			decoded.Items[label] = entry
		}
	}

	return &Vault{
		UpdatedAt: decoded.UpdatedAt,
		Items:     decoded.Items,
		filePath:  path,
		revision:  sha256.Sum256(raw),
		fileID:    fileID,
		slots:     slots,
		dek:       dek,
	}, nil
}

var (
	encodeHeader     = vaultfile.EncodeHeader
	decodeHeader     = vaultfile.DecodeHeader
	findPasswordSlot = vaultfile.FindPasswordSlot
	newPasswordSlot  = vaultfile.NewPasswordSlot
	wrapDEK          = vaultfile.WrapDEK
	unwrapDEK        = vaultfile.UnwrapDEK
)

func encrypt(plaintext, key, aad []byte) ([]byte, error) {
	return cryptox.Seal(key, plaintext, aad)
}

func keychainAccount(fileID, slotID [idLen]byte) string {
	return "fob/" + hex.EncodeToString(fileID[:]) + "/" + hex.EncodeToString(slotID[:])
}
