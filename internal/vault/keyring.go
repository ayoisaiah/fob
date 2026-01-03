package vault

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"syscall"

	"golang.org/x/term"
)

const (
	// Service name used in the OS Keychain
	// Mac: Shows as "fob-cli" in Keychain Access
	// Windows: Shows as "Generic Credential: fob-cli"
	keyringService = "fob-cli"

	// The specific key identifier
	keyringUser = "master-key"
)

// GetMasterKey retrieves the 32-byte AES key from the system keyring.
// If it doesn't exist (first run), it creates a new one and saves it.
// func GetMasterKey() ([]byte, error) {
// 	// 1. Try to fetch existing key
// 	hexKey, err := keyring.Get(keyringService, keyringUser)
//
// 	// Case A: Key found
// 	if err == nil {
// 		key, err := hex.DecodeString(hexKey)
// 		if err != nil {
// 			return nil, fmt.Errorf(
// 				"corrupt key data in system keyring: %w",
// 				err,
// 			)
// 		}
// 		if len(key) != 32 {
// 			return nil, fmt.Errorf(
// 				"invalid key length in system keyring (expected 32 bytes)",
// 			)
// 		}
// 		return key, nil
// 	}
//
// 	// Case B: Real Error (e.g., User clicked "Deny", or D-Bus missing on Linux)
// 	if !errors.Is(err, keyring.ErrNotFound) {
// 		return nil, fmt.Errorf("system keyring error: %w", err)
// 	}
//
// 	// Case C: Key Not Found -> Generate New One (First Run)
// 	newKey := make([]byte, 32) // AES-256
// 	if _, err := rand.Read(newKey); err != nil {
// 		return nil, fmt.Errorf("failed to generate random key: %w", err)
// 	}
//
// 	// Encode to Hex for safe string storage
// 	encodedKey := hex.EncodeToString(newKey)
//
// 	// Save to Keyring
// 	if err := keyring.Set(keyringService, keyringUser, encodedKey); err != nil {
// 		return nil, fmt.Errorf("failed to save new key to keyring: %w", err)
// 	}
//
// 	return newKey, nil
// }

// GetMasterKey asks the user for a password and hashes it to create the encryption key.
func GetMasterKey() ([]byte, error) {
	// 1. Check for Environment Variable (Great for scripts/testing)
	// Usage: FOB_PASS=mypassword fob github
	if envPass := os.Getenv("FOB_PASS"); envPass != "" {
		return deriveKey(envPass), nil
	}

	// 2. Interactive Prompt
	fmt.Fprint(os.Stderr, "🔒 Enter vault password: ")
	bytePass, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Fprintln(os.Stderr) // Newline
	if err != nil {
		return nil, fmt.Errorf("failed to read password: %w", err)
	}

	if len(bytePass) == 0 {
		return nil, errors.New("password cannot be empty")
	}

	return deriveKey(string(bytePass)), nil
}

// deriveKey turns a user string into a 32-byte AES key.
// In production, use Argon2 or PBKDF2. For MVP, SHA256 is fine.
func deriveKey(password string) []byte {
	hash := sha256.Sum256([]byte(password))
	return hash[:]
}
