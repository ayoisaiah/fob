package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/ayoisaiah/fob/pkg/config"
)

// SlotType identifies how a key slot wraps the vault data key.
type SlotType uint8

const (
	// SlotTypePassword wraps the DEK with an Argon2id key derived from the master password.
	SlotTypePassword SlotType = 1
	// SlotTypeKeychain wraps the DEK with a random 32-byte key stored in the OS keychain.
	SlotTypeKeychain SlotType = 2
)

// Slot holds the parsed binary header representation of a single key slot.
type Slot struct {
	Salt       []byte
	Nonce      []byte
	WrappedDEK []byte
	KDFParams  argon2Params
	ID         [idLen]byte
	Type       SlotType
}

// Vault represents the in-memory state of the application.
type Vault struct {
	UpdatedAt      time.Time            `json:"updated_at"`
	Items          map[string]Item      `json:"items"`
	SlotCreated    map[string]time.Time `json:"slot_created,omitempty"`
	passwordSlotID *[idLen]byte
	filePath       string
	dek            []byte
	slots          []Slot
	fileID         [idLen]byte
	revision       [sha256.Size]byte
}

// Item represents a single 2FA service.
type Item struct {
	CreatedAt time.Time        `json:"created_at"`
	Issuer    string           `json:"issuer"`
	Account   string           `json:"account"`
	Secret    string           `json:"secret"`
	Algorithm config.Algorithm `json:"algorithm"`
	Type      config.OTPType   `json:"type"`
	Digits    int              `json:"digits"`
	Period    int              `json:"period"`
	PinOrder  int              `json:"pin_order,omitempty"`
	Pinned    bool             `json:"pinned,omitempty"`
}

// Label returns the formatted identifier (issuer or issuer:account).
func (i *Item) Label() string {
	if i.Account == "" {
		return i.Issuer
	}

	return fmt.Sprintf("%s:%s", i.Issuer, i.Account)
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
		Items:          make(map[string]Item),
		filePath:       path,
		fileID:         fileID,
		dek:            dek,
		slots:          []Slot{slot},
		passwordSlotID: &slot.ID,
		SlotCreated: map[string]time.Time{
			hex.EncodeToString(slot.ID[:]): time.Now().UTC(),
		},
	}, nil
}

// Lock clears the data key and releases the decrypted entries.
func (v *Vault) Lock() {
	clear(v.dek)
	v.dek = nil
	clear(v.Items)
	clear(v.SlotCreated)
}
