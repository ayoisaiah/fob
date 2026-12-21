package cryptox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"io"
)

// NewGCM returns an AES-GCM AEAD initialized with key.
func NewGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	return cipher.NewGCM(block)
}

// Seal encrypts plaintext with a fresh random nonce and returns nonce || ciphertext.
func Seal(key, plaintext, aad []byte) ([]byte, error) {
	gcm, err := NewGCM(key)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	return gcm.Seal(nonce, nonce, plaintext, aad), nil
}

// SealDetached encrypts plaintext with a fresh random nonce and returns nonce and ciphertext separately.
func SealDetached(key, plaintext, aad []byte) (nonce, ciphertext []byte, err error) {
	gcm, err := NewGCM(key)
	if err != nil {
		return nil, nil, err
	}

	nonce = make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, err
	}

	return nonce, gcm.Seal(nil, nonce, plaintext, aad), nil
}

// Open decrypts nonce || ciphertext produced by Seal.
func Open(key, ciphertext, aad []byte) ([]byte, error) {
	gcm, err := NewGCM(key)
	if err != nil {
		return nil, err
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, fmt.Errorf("ciphertext too short")
	}

	nonce, body := ciphertext[:nonceSize], ciphertext[nonceSize:]

	return gcm.Open(nil, nonce, body, aad)
}

// OpenDetached decrypts ciphertext using the provided detached nonce.
func OpenDetached(key, nonce, ciphertext, aad []byte) ([]byte, error) {
	gcm, err := NewGCM(key)
	if err != nil {
		return nil, err
	}

	if len(nonce) != gcm.NonceSize() {
		return nil, fmt.Errorf("invalid nonce length")
	}

	return gcm.Open(nil, nonce, ciphertext, aad)
}
