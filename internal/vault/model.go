package vault

import (
	"crypto/sha256"
	"time"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/vaultfile"
)

// SlotType identifies how a key slot wraps the vault data key.
type SlotType = vaultfile.SlotType

const (
	// SlotTypePassword wraps the DEK with an Argon2id key derived from the master password.
	SlotTypePassword = vaultfile.SlotTypePassword
	// SlotTypeKeychain wraps the DEK with a random 32-byte key stored in the OS keychain.
	SlotTypeKeychain = vaultfile.SlotTypeKeychain
)

// Slot holds the parsed binary header representation of a single key slot.
type Slot = vaultfile.Slot

// Vault represents the in-memory state of the application.
type Vault struct {
	UpdatedAt            time.Time
	Items                map[string]account.Entry
	filePath             string
	dek                  []byte
	slots                []Slot
	fileID               [idLen]byte
	revision             [sha256.Size]byte
	unlockedWithPassword bool
}

// NewVault creates a fresh, empty v3 vault with a random file ID, DEK, and password slot.
func NewVault(path, password string) (*Vault, error) {
	fileID, err := generateID("file id")
	if err != nil {
		return nil, err
	}

	dek, err := generateRandomBytes(dekLen, "data key")
	if err != nil {
		return nil, err
	}

	slot, err := newPasswordSlot(fileID, dek, password, defaultArgon2Params())
	if err != nil {
		clear(dek)
		return nil, err
	}

	return &Vault{
		Items:                make(map[string]account.Entry),
		filePath:             path,
		fileID:               fileID,
		dek:                  dek,
		slots:                []Slot{slot},
		unlockedWithPassword: true,
	}, nil
}

// Lock clears the data key and releases the decrypted entries.
func (v *Vault) Lock() {
	clear(v.dek)
	v.dek = nil
	clear(v.Items)
}
