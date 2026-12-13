package vault

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const (
	vaultMagic       = "FOBV"
	vaultFileVersion = byte(2)
	kdfArgon2id      = byte(1)
	headerBaseSize   = 4 + 1 + 1 + 4 + 4 + 1 + 1 // magic + ver + kdf + time + mem + threads + saltLen
)

var (
	ErrVaultChanged = errors.New("vault changed on disk, retry the operation")
	ErrCorruptVault = errors.New("corrupt vault file")
	ErrUnlockFailed = errors.New("failed to decrypt vault (wrong password or tampered file)")
)

// Save encrypts and writes the vault to disk atomically under a file lock.
func (v *Vault) Save() error {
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

	// Compare under the same lock as the rename, including first creation and migration.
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

	if len(v.salt) == 0 || len(v.masterKey) == 0 {
		return errors.New("vault encryption key is not initialized")
	}

	v.UpdatedAt = time.Now()

	plaintext, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("json marshal error: %w", err)
	}

	header := encodeHeader(v.kdfParams, v.salt)

	ciphertext, err := encrypt(plaintext, v.masterKey, header)
	if err != nil {
		return fmt.Errorf("encryption error: %w", err)
	}

	payload := make([]byte, 0, len(header)+len(ciphertext))
	payload = append(payload, header...)
	payload = append(payload, ciphertext...)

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

	return nil
}

// Load reads, decrypts, and unmarshals the vault.
// If the vault file does not exist, a new in-memory vault is returned.
// Legacy v1 (SHA-256) vaults are transparently decrypted and upgraded to v2 (Argon2id).
func Load(path, password string) (*Vault, error) {
	v, err := OpenExisting(path, password)
	if errors.Is(err, os.ErrNotExist) {
		return NewVault(path, password)
	}

	return v, err
}

// OpenExisting unlocks a saved vault without creating a new one.
func OpenExisting(path, password string) (*Vault, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read vault file: %w", err)
	}

	if len(raw) >= len(vaultMagic) && string(raw[:len(vaultMagic)]) == vaultMagic {
		return loadV2(path, password, raw)
	}

	return loadAndMigrateV1(path, password, raw)
}

func loadV2(path, password string, raw []byte) (*Vault, error) {
	header, params, salt, ciphertext, err := decodeHeader(raw)
	if err != nil {
		return nil, err
	}

	key := deriveArgon2idKey(password, salt, params)

	plaintext, err := decrypt(ciphertext, key, header)
	if err != nil {
		return nil, ErrUnlockFailed
	}

	var v Vault
	if err := json.Unmarshal(plaintext, &v); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCorruptVault, err)
	}

	v.filePath = path
	v.revision = sha256.Sum256(raw)
	v.masterKey = key
	v.salt = salt

	v.kdfParams = params
	if v.Items == nil {
		v.Items = make(map[string]Item)
	}

	return &v, nil
}

func loadAndMigrateV1(path, password string, raw []byte) (*Vault, error) {
	legacyKey := deriveLegacySHA256Key(password)

	plaintext, err := decrypt(raw, legacyKey, nil)
	if err != nil {
		return nil, ErrUnlockFailed
	}

	var v Vault
	if err := json.Unmarshal(plaintext, &v); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCorruptVault, err)
	}

	salt, err := generateSalt()
	if err != nil {
		return nil, err
	}

	params := defaultArgon2Params()
	v.filePath = path
	v.revision = sha256.Sum256(raw)
	v.salt = salt
	v.kdfParams = params

	v.masterKey = deriveArgon2idKey(password, salt, params)
	if v.Items == nil {
		v.Items = make(map[string]Item)
	}

	// Persist upgrade to Argon2id format immediately.
	if err := v.Save(); err != nil {
		return nil, fmt.Errorf("failed to upgrade vault format: %w", err)
	}

	return &v, nil
}

func encodeHeader(p argon2Params, salt []byte) []byte {
	buf := make([]byte, headerBaseSize+len(salt))
	copy(buf[0:4], vaultMagic)
	buf[4] = vaultFileVersion
	buf[5] = kdfArgon2id
	binary.BigEndian.PutUint32(buf[6:10], p.Time)
	binary.BigEndian.PutUint32(buf[10:14], p.Memory)
	buf[14] = p.Threads
	buf[15] = byte(len(salt)) //nolint:gosec // Salt length is 16 bytes.
	copy(buf[headerBaseSize:], salt)

	return buf
}

func decodeHeader(
	raw []byte,
) (header []byte, params argon2Params, salt, ciphertext []byte, err error) {
	if len(raw) < headerBaseSize {
		return nil, argon2Params{}, nil, nil, fmt.Errorf("%w: truncated header", ErrCorruptVault)
	}

	if !bytes.Equal(raw[0:4], []byte(vaultMagic)) {
		return nil, argon2Params{}, nil, nil, fmt.Errorf("%w: invalid magic", ErrCorruptVault)
	}

	if raw[4] != vaultFileVersion {
		return nil, argon2Params{}, nil, nil, fmt.Errorf(
			"%w: unsupported version %d",
			ErrCorruptVault,
			raw[4],
		)
	}

	if raw[5] != kdfArgon2id {
		return nil, argon2Params{}, nil, nil, fmt.Errorf(
			"%w: unsupported kdf %d",
			ErrCorruptVault,
			raw[5],
		)
	}

	params = argon2Params{
		Time:    binary.BigEndian.Uint32(raw[6:10]),
		Memory:  binary.BigEndian.Uint32(raw[10:14]),
		Threads: raw[14],
	}
	// The header is unauthenticated until decryption. Only accept the profile written by v2.
	if params != defaultArgon2Params() {
		return nil, argon2Params{}, nil, nil, fmt.Errorf(
			"%w: invalid kdf parameters",
			ErrCorruptVault,
		)
	}

	saltLen := int(raw[15])
	if saltLen < 8 || len(raw) < headerBaseSize+saltLen {
		return nil, argon2Params{}, nil, nil, fmt.Errorf("%w: invalid salt", ErrCorruptVault)
	}

	headerEnd := headerBaseSize + saltLen
	header = raw[:headerEnd]
	salt = raw[headerBaseSize:headerEnd]
	ciphertext = raw[headerEnd:]

	return header, params, salt, ciphertext, nil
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
