package vault

import (
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/ayoisaiah/fob/pkg/config"
)

// Vault represents the in-memory state of the application.
type Vault struct {
	UpdatedAt time.Time       `json:"updated_at"`
	Items     map[string]Item `json:"items"`
	filePath  string
	masterKey []byte
	salt      []byte
	Version   int `json:"version"`
	kdfParams argon2Params
	revision  [sha256.Size]byte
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
	Pinned    bool             `json:"pinned,omitempty"`
}

// Label returns the formatted identifier (issuer or issuer:account).
func (i *Item) Label() string {
	if i.Account == "" {
		return i.Issuer
	}

	return fmt.Sprintf("%s:%s", i.Issuer, i.Account)
}

// NewVault creates a fresh, empty vault with a newly generated salt and derived key.
func NewVault(path, password string) (*Vault, error) {
	salt, err := generateSalt()
	if err != nil {
		return nil, err
	}

	params := defaultArgon2Params()
	key := deriveArgon2idKey(password, salt, params)

	return &Vault{
		Version:   1,
		Items:     make(map[string]Item),
		filePath:  path,
		masterKey: key,
		salt:      salt,
		kdfParams: params,
	}, nil
}

// Lock clears the derived key and releases the decrypted entries.
func (v *Vault) Lock() {
	clear(v.masterKey)
	v.masterKey = nil
	clear(v.Items)
}
