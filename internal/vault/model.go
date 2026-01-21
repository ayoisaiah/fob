package vault

import (
	"fmt"
	"time"

	"github.com/ayoisaiah/fob/pkg/config"
)

// Vault represents the in-memory state of the application.
type Vault struct {
	Version   int             `json:"version"`
	Items     map[string]Item `json:"items"`
	UpdatedAt time.Time       `json:"updated_at"`
	filePath  string
	masterKey []byte
	dirty     bool // tracks if we need to save
}

// Item represents a single 2FA service.
type Item struct {
	Issuer    string           `json:"Issuer"`
	Account   string           `json:"account"`
	Secret    string           `json:"secret"`
	Digits    int              `json:"digits"`
	Period    int              `json:"period"`
	Algorithm config.Algorithm `json:"algorithm"`
	Type      config.OTPType   `json:"type"`
	Counter   uint64           `json:"counter"` // Needed for HOTP
	CreatedAt time.Time        `json:"created_at"`
}

// Label returns the formatted identifier (name or name:account).
func (i Item) Label() string {
	if i.Account == "" {
		return i.Issuer
	}

	return fmt.Sprintf("%s:%s", i.Issuer, i.Account)
}

// NewVault creates a fresh, empty vault.
func NewVault(path string, masterKey []byte) *Vault {
	return &Vault{
		Version:   1,
		Items:     make(map[string]Item),
		filePath:  path,
		masterKey: masterKey,
	}
}
