package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// Save encrypts and writes the vault to disk atomically.
func (v *Vault) Save() error {
	// 1. Serialize to JSON
	v.UpdatedAt = time.Now()
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("json marshal error: %w", err)
	}

	// 2. Encrypt
	encryptedData, err := encrypt(data, v.masterKey)
	if err != nil {
		return fmt.Errorf("encryption error: %w", err)
	}

	// 3. Atomic Write (Write to temp -> Rename)
	// Create temp file in the same directory to ensure atomic rename works
	dir := filepath.Dir(v.filePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	tmpFile, err := os.CreateTemp(dir, "fob-save-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	defer os.Remove(tmpFile.Name()) // Clean up if we fail before rename

	if _, err := tmpFile.Write(encryptedData); err != nil {
		return fmt.Errorf("failed to write data: %w", err)
	}
	if err := tmpFile.Sync(); err != nil {
		return fmt.Errorf("failed to sync data: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	// The Atomic Switch
	if err := os.Rename(tmpFile.Name(), v.filePath); err != nil {
		return fmt.Errorf("failed to rename file: %w", err)
	}

	v.dirty = false
	return nil
}

// Load reads, decrypts, and unmarshals the vault.
func Load(path string, masterKey []byte) (*Vault, error) {
	// 1. Read File
	encryptedData, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Return a new empty vault if file doesn't exist
			return NewVault(path, masterKey), nil
		}
		return nil, fmt.Errorf("failed to read vault file: %w", err)
	}

	// 2. Decrypt
	data, err := decrypt(encryptedData, masterKey)
	if err != nil {
		return nil, fmt.Errorf("decryption failed (wrong password?): %w", err)
	}

	// 3. Unmarshal
	var v Vault
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("corrupt vault data: %w", err)
	}

	v.filePath = path
	v.masterKey = masterKey
	if v.Items == nil {
		v.Items = make(map[string]Item)
	}

	return &v, nil
}

// --- Crypto Helpers (AES-GCM) ---

func encrypt(plaintext, key []byte) ([]byte, error) {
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

	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

func decrypt(ciphertext, key []byte) ([]byte, error) {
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
		return nil, fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	return gcm.Open(nil, nonce, ciphertext, nil)
}
