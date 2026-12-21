package vault

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/ayoisaiah/fob/internal/account"
)

const (
	vaultMagic       = "FOBV"
	vaultFileVersion = byte(3)
	kdfArgon2id      = byte(1)

	idLen            = 16
	dekLen           = 32
	gcmNonceLen      = 12
	gcmTagLen        = 16
	wrappedDEKLen    = dekLen + gcmTagLen
	headerPrefixSize = 4 + 1 + idLen + 1 // magic + ver + file_id + slot_count
	slotAADSize      = idLen + idLen + 1 // file_id + slot_id + type
	maxSlotCount     = 32
	passwordKDFSize  = 1 + 4 + 4 + 1 + 1 // kdf + time + memory + threads + salt_len
)

var (
	ErrVaultChanged = errors.New(
		"vault changed on disk by another process; close and reopen fob (or re-run the command) and retry",
	)
	ErrVaultBusy    = errors.New("vault is busy")
	ErrCorruptVault = errors.New("corrupt vault file")
	ErrUnlockFailed = errors.New("failed to decrypt vault (wrong password or tampered file)")
	ErrNotFobVault  = errors.New("not a fob vault")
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

	if err := v.save(items, slots); err != nil {
		return err
	}

	v.Items, v.slots = items, slots

	return nil
}

// save encrypts and writes items and slots to disk atomically under a file lock.
func (v *Vault) save(items map[string]account.Entry, slots []Slot) error {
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

	payload, err := v.seal(items, slots, now)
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
	updatedAt time.Time,
) ([]byte, error) {
	if len(v.dek) != dekLen || len(slots) == 0 {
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

	ciphertext, err := encrypt(plaintext, v.dek, header)
	if err != nil {
		return nil, fmt.Errorf("encryption error: %w", err)
	}

	out := make([]byte, 0, len(header)+len(ciphertext))
	out = append(out, header...)
	out = append(out, ciphertext...)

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
	if password == "" {
		return nil, errors.New("backup password cannot be empty")
	}

	v, err := NewVault("", password)
	if err != nil {
		return nil, err
	}
	defer v.Lock()

	if _, err := stageImport(v.Items, entries, false); err != nil {
		return nil, err
	}

	return v.seal(v.Items, v.slots, time.Now())
}

// UnmarshalEncryptedBackup decrypts a v3 encrypted backup file using passwordFn.
func UnmarshalEncryptedBackup(
	raw []byte,
	passwordFn func() (string, error),
) ([]account.Entry, int, error) {
	//nolint:dogsled // Only slots are needed to validate KDF params.
	_, _, slots, _, err := decodeHeader(raw)
	if err != nil {
		return nil, 0, err
	}

	pwSlot, err := findPasswordSlot(slots)
	if err != nil {
		return nil, 0, err
	}

	if err := validateBackupArgon2Params(pwSlot.KDFParams); err != nil {
		return nil, 0, err
	}

	if passwordFn == nil {
		return nil, 0, errors.New("encrypted fob backup requires a password")
	}

	password, err := passwordFn()
	if err != nil {
		return nil, 0, err
	}

	if password == "" {
		return nil, 0, errors.New("backup password cannot be empty")
	}

	v, err := openBytesWithPassword("", raw, password)
	if err != nil {
		return nil, 0, err
	}
	defer v.Lock()

	items := v.List()
	if len(items) == 0 {
		return nil, 0, errors.New("no OTP accounts found in encrypted backup")
	}

	for i := range items {
		if err := items[i].Normalize(); err != nil {
			return nil, 0, fmt.Errorf("TOTP entry %d: %w", i+1, err)
		}
	}

	return items, 0, nil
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

	v.passwordSlotID = &slot.ID

	return v, nil
}

func findPasswordSlot(slots []Slot) (*Slot, error) {
	for i := range slots {
		if slots[i].Type == SlotTypePassword {
			return &slots[i], nil
		}
	}

	return nil, ErrUnlockFailed
}

func openWithDEK(
	path string,
	raw, header []byte,
	fileID [idLen]byte,
	slots []Slot,
	ciphertext, dek []byte,
) (*Vault, error) {
	plaintext, err := decrypt(ciphertext, dek, header)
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

func encodeHeader(fileID [idLen]byte, slots []Slot) []byte {
	size := headerPrefixSize
	for _, s := range slots {
		size += 1 + idLen + gcmNonceLen + wrappedDEKLen
		if s.Type == SlotTypePassword {
			size += passwordKDFSize + len(s.Salt)
		}
	}

	buf := make([]byte, size)
	copy(buf[0:4], vaultMagic)
	buf[4] = vaultFileVersion
	copy(buf[5:5+idLen], fileID[:])
	buf[5+idLen] = byte(len(slots)) //nolint:gosec // Bounded by maxSlotCount.

	offset := headerPrefixSize
	for _, s := range slots {
		buf[offset] = byte(s.Type)
		offset++
		copy(buf[offset:offset+idLen], s.ID[:])
		offset += idLen

		if s.Type == SlotTypePassword {
			buf[offset] = kdfArgon2id
			offset++
			binary.BigEndian.PutUint32(buf[offset:offset+4], s.KDFParams.Time)
			offset += 4
			binary.BigEndian.PutUint32(buf[offset:offset+4], s.KDFParams.Memory)
			offset += 4
			buf[offset] = s.KDFParams.Threads
			offset++
			buf[offset] = byte(len(s.Salt)) //nolint:gosec // Bounded by maxSaltLen.
			offset++
			copy(buf[offset:offset+len(s.Salt)], s.Salt)
			offset += len(s.Salt)
		}

		copy(buf[offset:offset+gcmNonceLen], s.Nonce)
		offset += gcmNonceLen
		copy(buf[offset:offset+wrappedDEKLen], s.WrappedDEK)
		offset += wrappedDEKLen
	}

	return buf
}

func decodeHeader(
	raw []byte,
) (header []byte, fileID [idLen]byte, slots []Slot, ciphertext []byte, err error) {
	if len(raw) <= len(vaultMagic) || !bytes.Equal(raw[0:4], []byte(vaultMagic)) ||
		raw[4] != vaultFileVersion {
		return nil, [idLen]byte{}, nil, nil, ErrNotFobVault
	}

	if len(raw) < headerPrefixSize {
		return nil, [idLen]byte{}, nil, nil, fmt.Errorf("%w: truncated header", ErrCorruptVault)
	}

	copy(fileID[:], raw[5:5+idLen])

	slotCount := int(raw[5+idLen])
	if slotCount == 0 || slotCount > maxSlotCount {
		return nil, [idLen]byte{}, nil, nil, fmt.Errorf("%w: invalid slot count", ErrCorruptVault)
	}

	offset := headerPrefixSize
	slots = make([]Slot, 0, slotCount)
	seenIDs := make(map[[idLen]byte]struct{}, slotCount)
	passwordSlots := 0

	for range slotCount {
		slot, next, err := decodeSlot(raw, offset)
		if err != nil {
			return nil, [idLen]byte{}, nil, nil, err
		}

		if slot.Type == SlotTypePassword {
			passwordSlots++
			if passwordSlots > 1 {
				return nil, [idLen]byte{}, nil, nil, fmt.Errorf(
					"%w: multiple password slots",
					ErrCorruptVault,
				)
			}
		}

		if _, dup := seenIDs[slot.ID]; dup {
			return nil, [idLen]byte{}, nil, nil, fmt.Errorf(
				"%w: duplicate slot id",
				ErrCorruptVault,
			)
		}

		seenIDs[slot.ID] = struct{}{}
		slots = append(slots, slot)
		offset = next
	}

	if passwordSlots != 1 {
		return nil, [idLen]byte{}, nil, nil, fmt.Errorf(
			"%w: expected exactly one password slot",
			ErrCorruptVault,
		)
	}

	if len(raw)-offset < gcmNonceLen+gcmTagLen {
		return nil, [idLen]byte{}, nil, nil, fmt.Errorf("%w: ciphertext too short", ErrCorruptVault)
	}

	return raw[:offset], fileID, slots, raw[offset:], nil
}

func decodeSlot(raw []byte, offset int) (Slot, int, error) {
	if len(raw)-offset < 1+idLen {
		return Slot{}, 0, fmt.Errorf("%w: truncated slot", ErrCorruptVault)
	}

	slot := Slot{
		Type: SlotType(raw[offset]),
	}
	offset++
	copy(slot.ID[:], raw[offset:offset+idLen])
	offset += idLen

	switch slot.Type {
	case SlotTypePassword:
		if len(raw)-offset < passwordKDFSize {
			return Slot{}, 0, fmt.Errorf("%w: truncated kdf params", ErrCorruptVault)
		}

		if raw[offset] != kdfArgon2id {
			return Slot{}, 0, fmt.Errorf("%w: unsupported kdf %d", ErrCorruptVault, raw[offset])
		}

		offset++

		params := argon2Params{
			Time:    binary.BigEndian.Uint32(raw[offset : offset+4]),
			Memory:  binary.BigEndian.Uint32(raw[offset+4 : offset+8]),
			Threads: raw[offset+8],
		}
		if err := validateArgon2Params(params); err != nil {
			return Slot{}, 0, err
		}

		saltLen := int(raw[offset+9])
		offset += 10

		if saltLen < minSaltLen || saltLen > maxSaltLen || len(raw)-offset < saltLen {
			return Slot{}, 0, fmt.Errorf("%w: invalid salt", ErrCorruptVault)
		}

		slot.KDFParams = params
		slot.Salt = bytes.Clone(raw[offset : offset+saltLen])
		offset += saltLen
	case SlotTypeKeychain:
	default:
		return Slot{}, 0, fmt.Errorf("%w: unsupported slot type %d", ErrCorruptVault, slot.Type)
	}

	if len(raw)-offset < gcmNonceLen+wrappedDEKLen {
		return Slot{}, 0, fmt.Errorf("%w: truncated wrapped key", ErrCorruptVault)
	}

	slot.Nonce = bytes.Clone(raw[offset : offset+gcmNonceLen])
	offset += gcmNonceLen
	slot.WrappedDEK = bytes.Clone(raw[offset : offset+wrappedDEKLen])
	offset += wrappedDEKLen

	return slot, offset, nil
}

func newPasswordSlot(
	fileID [idLen]byte,
	dek []byte,
	password string,
	params argon2Params,
) (Slot, error) {
	if err := validateArgon2Params(params); err != nil {
		return Slot{}, err
	}

	slotID, err := generateID("slot id")
	if err != nil {
		return Slot{}, err
	}

	salt, err := generateSalt()
	if err != nil {
		return Slot{}, err
	}

	kek := deriveArgon2idKey(password, salt, params)
	defer clear(kek)

	nonce, wrapped, err := wrapDEK(dek, kek, fileID, slotID, SlotTypePassword)
	if err != nil {
		return Slot{}, err
	}

	return Slot{
		Type:       SlotTypePassword,
		ID:         slotID,
		KDFParams:  params,
		Salt:       salt,
		Nonce:      nonce,
		WrappedDEK: wrapped,
	}, nil
}

func slotAAD(fileID, slotID [idLen]byte, slotType SlotType) []byte {
	aad := make([]byte, slotAADSize)
	copy(aad[0:idLen], fileID[:])
	copy(aad[idLen:idLen*2], slotID[:])
	aad[idLen*2] = byte(slotType)

	return aad
}

func keychainAccount(fileID, slotID [idLen]byte) string {
	return "fob/" + hex.EncodeToString(fileID[:]) + "/" + hex.EncodeToString(slotID[:])
}

func wrapDEK(
	dek, kek []byte,
	fileID, slotID [idLen]byte,
	slotType SlotType,
) (nonce, wrapped []byte, err error) {
	block, err := aes.NewCipher(kek)
	if err != nil {
		return nil, nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}

	nonce = make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, err
	}

	wrapped = gcm.Seal(nil, nonce, dek, slotAAD(fileID, slotID, slotType))

	return nonce, wrapped, nil
}

func unwrapDEK(slot *Slot, fileID [idLen]byte, kek []byte) ([]byte, error) {
	block, err := aes.NewCipher(kek)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	if len(slot.Nonce) != gcm.NonceSize() {
		return nil, fmt.Errorf("%w: invalid slot nonce", ErrCorruptVault)
	}

	return gcm.Open(nil, slot.Nonce, slot.WrappedDEK, slotAAD(fileID, slot.ID, slot.Type))
}

// --- Crypto Helpers (AES-256-GCM) ---

func encrypt(plaintext, key, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	return gcm.Seal(nonce, nonce, plaintext, aad), nil
}

func decrypt(ciphertext, key, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, fmt.Errorf("%w: ciphertext too short", ErrCorruptVault)
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]

	return gcm.Open(nil, nonce, ciphertext, aad)
}
