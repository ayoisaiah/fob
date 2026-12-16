package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"
)

const (
	fobEncryptedVersion = 1
	fobKDFName          = "argon2id"
	fobCipherName       = "aes-256-gcm"
	fobArgon2Time       = 3
	fobArgon2Memory     = 64 * 1024 // 64 MiB in KiB
	fobArgon2Threads    = 4
	fobKeyLen           = 32
	fobSaltLen          = 16
	fobNonceLen         = 12

	fobMinArgon2Time    = 1
	fobMaxArgon2Time    = 16
	fobMinArgon2Memory  = 8 * 1024   // 8 MiB in KiB
	fobMaxArgon2Memory  = 256 * 1024 // 256 MiB in KiB
	fobMinArgon2Threads = 1
	fobMaxArgon2Threads = 16
	fobMinSaltLen       = 16
	fobMaxSaltLen       = 64

	fobBackupAADPrefix = "fob-backup-v1"
)

type fobEncryptedKDF struct {
	Name    string `json:"name"`
	Salt    string `json:"salt"`
	Time    uint32 `json:"time"`
	Memory  uint32 `json:"memory"`
	Threads uint8  `json:"threads"`
}

type fobEncryptedCipher struct {
	Name  string `json:"name"`
	Nonce string `json:"nonce"`
}

type fobEncryptedBackup struct {
	Cipher     fobEncryptedCipher `json:"cipher"`
	Ciphertext string             `json:"ciphertext"`
	KDF        fobEncryptedKDF    `json:"kdf"`
	Version    int                `json:"version"`
	Encrypted  bool               `json:"encrypted"`
}

// FormatEncryptedFobBackup serializes entries into an encrypted fob JSON backup
// using Argon2id key derivation and AES-256-GCM authenticated encryption.
func FormatEncryptedFobBackup(entries []NewOpts, password string) ([]byte, error) {
	if password == "" {
		return nil, errors.New("backup password cannot be empty")
	}

	plaintext, err := formatFobBackup(entries)
	if err != nil {
		return nil, err
	}

	salt := make([]byte, fobSaltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("generate backup salt: %w", err)
	}

	key := argon2.IDKey(
		[]byte(password),
		salt,
		fobArgon2Time,
		fobArgon2Memory,
		fobArgon2Threads,
		fobKeyLen,
	)
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}

	nonce := make([]byte, fobNonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate backup nonce: %w", err)
	}

	kdf := fobEncryptedKDF{
		Name:    fobKDFName,
		Time:    fobArgon2Time,
		Memory:  fobArgon2Memory,
		Threads: fobArgon2Threads,
		Salt:    base64.StdEncoding.EncodeToString(salt),
	}
	cipherMeta := fobEncryptedCipher{
		Name:  fobCipherName,
		Nonce: base64.StdEncoding.EncodeToString(nonce),
	}

	aad := fobBackupAAD(fobEncryptedVersion, kdf, cipherMeta)
	ciphertext := gcm.Seal(nil, nonce, plaintext, aad)

	out := fobEncryptedBackup{
		Version:    fobEncryptedVersion,
		Encrypted:  true,
		KDF:        kdf,
		Cipher:     cipherMeta,
		Ciphertext: base64.StdEncoding.EncodeToString(ciphertext),
	}

	return marshalIndentedJSON(out)
}

func decryptFobBackup(data []byte, passwordFn func() (string, error)) ([]byte, error) {
	var backup fobEncryptedBackup
	if json.Unmarshal(data, &backup) != nil {
		return nil, errors.New("invalid encrypted fob JSON backup")
	}

	if backup.Version != fobEncryptedVersion || !backup.Encrypted {
		return nil, errors.New("invalid encrypted fob JSON backup")
	}

	if backup.KDF.Name != fobKDFName || backup.Cipher.Name != fobCipherName {
		return nil, errors.New("unsupported encrypted fob backup parameters")
	}

	if err := validateFobKDFParams(backup.KDF); err != nil {
		return nil, err
	}

	salt, err := base64.StdEncoding.DecodeString(backup.KDF.Salt)
	if err != nil || len(salt) < fobMinSaltLen || len(salt) > fobMaxSaltLen {
		return nil, errors.New("invalid encrypted fob backup salt")
	}

	nonce, err := base64.StdEncoding.DecodeString(backup.Cipher.Nonce)
	if err != nil || len(nonce) != fobNonceLen {
		return nil, errors.New("invalid encrypted fob backup nonce")
	}

	ciphertext, err := base64.StdEncoding.DecodeString(backup.Ciphertext)
	if err != nil || len(ciphertext) == 0 {
		return nil, errors.New("invalid encrypted fob backup ciphertext")
	}

	if passwordFn == nil {
		return nil, errors.New("encrypted fob backup requires a password")
	}

	password, err := passwordFn()
	if err != nil {
		return nil, err
	}

	if password == "" {
		return nil, errors.New("backup password cannot be empty")
	}

	key := argon2.IDKey(
		[]byte(password),
		salt,
		backup.KDF.Time,
		backup.KDF.Memory,
		backup.KDF.Threads,
		fobKeyLen,
	)
	defer clear(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}

	aad := fobBackupAAD(backup.Version, backup.KDF, backup.Cipher)

	plaintext, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, errors.New("failed to decrypt fob backup (wrong password or tampered file)")
	}

	return plaintext, nil
}

func validateFobKDFParams(kdf fobEncryptedKDF) error {
	if kdf.Time < fobMinArgon2Time || kdf.Time > fobMaxArgon2Time {
		return errors.New("invalid encrypted fob backup KDF time parameter")
	}

	if kdf.Memory < fobMinArgon2Memory || kdf.Memory > fobMaxArgon2Memory {
		return errors.New("invalid encrypted fob backup KDF memory parameter")
	}

	if kdf.Threads < fobMinArgon2Threads || kdf.Threads > fobMaxArgon2Threads {
		return errors.New("invalid encrypted fob backup KDF threads parameter")
	}

	return nil
}

func fobBackupAAD(version int, kdf fobEncryptedKDF, cipherMeta fobEncryptedCipher) []byte {
	return fmt.Appendf(
		nil,
		"%s:%d:%s:%d:%d:%d:%s:%s:%s",
		fobBackupAADPrefix,
		version,
		kdf.Name,
		kdf.Time,
		kdf.Memory,
		kdf.Threads,
		kdf.Salt,
		cipherMeta.Name,
		cipherMeta.Nonce,
	)
}
