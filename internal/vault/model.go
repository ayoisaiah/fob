package vault

import (
	"crypto/sha256"
	"time"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/vaultfile"
)

// Vault represents the in-memory state of the application.
type Vault struct {
	UpdatedAt            time.Time
	Items                map[string]account.Entry
	filePath             string
	dek                  []byte
	slots                []vaultfile.Slot
	fileID               [vaultfile.IDLen]byte
	revision             [sha256.Size]byte
	unlockedWithPassword bool
}

// NewVault creates a fresh, empty v3 vault with a random file ID, DEK, and password slot.
func NewVault(path, password string) (*Vault, error) {
	fileID, err := vaultfile.GenerateID("file id")
	if err != nil {
		return nil, err
	}

	dek, err := vaultfile.GenerateRandomBytes(vaultfile.DEKLen, "data key")
	if err != nil {
		return nil, err
	}

	slot, err := vaultfile.NewPasswordSlot(
		fileID,
		dek,
		password,
		vaultfile.DefaultArgon2Params(),
	)
	if err != nil {
		clear(dek)
		return nil, err
	}

	return &Vault{
		Items:                make(map[string]account.Entry),
		filePath:             path,
		fileID:               fileID,
		dek:                  dek,
		slots:                []vaultfile.Slot{slot},
		unlockedWithPassword: true,
	}, nil
}

// Lock clears the data key and releases the decrypted entries.
func (v *Vault) Lock() {
	clear(v.dek)
	v.dek = nil
	clear(v.Items)
}
