package vault

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/pkg/config"
)

var (
	errDuplicateSecret = &apperr.Error{
		Message: "an authenticator with this secret key already exists: %s",
	}

	errDuplicateAuth = &apperr.Error{
		Message: "authenticator '%s' already exists; use --force to overwrite",
	}

	ErrItemNotFound = errors.New("authenticator not found in vault")
)

// Add validates, normalizes, and stores a TOTP item in the vault, then saves to disk.
func (v *Vault) Add(newCfg *config.NewOpts) error {
	if err := v.stage(newCfg); err != nil {
		return err
	}

	return v.Save()
}

// StageImport checks the entire batch without writing or replacing existing accounts.
func (v *Vault) StageImport(entries []config.NewOpts) error {
	next := *v
	next.Items = maps.Clone(v.Items)

	for i, entry := range entries {
		entry.Force = false
		if _, exists := next.Items[entry.Label()]; exists {
			return fmt.Errorf("TOTP entry %d: duplicate account label", i+1)
		}

		if err := next.stage(&entry); err != nil {
			return fmt.Errorf("TOTP entry %d: %w", i+1, err)
		}
	}

	v.Items = next.Items

	return nil
}

func (v *Vault) stage(newCfg *config.NewOpts) error {
	if err := otp.ValidateParams(newCfg.Secret, newCfg.Period, newCfg.Digits); err != nil {
		return err
	}

	normalizedSecret := otp.NormalizeSecret(newCfg.Secret)
	key := newCfg.Label()

	if _, exists := v.Items[key]; exists && !newCfg.Force {
		return errDuplicateAuth.Fmt(key)
	}

	for existingKey, existingItem := range v.Items {
		if existingKey == key {
			continue
		}

		if normalizedSecret == otp.NormalizeSecret(existingItem.Secret) {
			return errDuplicateSecret.Fmt(existingItem.Label())
		}
	}

	algo := newCfg.Algorithm
	if algo == "" {
		algo = config.AlgoSHA1
	}

	v.Items[key] = Item{
		Issuer:    newCfg.Issuer,
		Pinned:    v.Items[key].Pinned,
		Account:   newCfg.Account,
		Secret:    normalizedSecret,
		Digits:    newCfg.Digits,
		Period:    newCfg.Period,
		Type:      config.TypeTOTP,
		Algorithm: algo,
		CreatedAt: time.Now(),
	}

	return nil
}

// Remove deletes an item by its exact key and saves the vault.
func (v *Vault) Remove(key string) error {
	if _, exists := v.Items[key]; !exists {
		return fmt.Errorf("%w: %s", ErrItemNotFound, key)
	}

	delete(v.Items, key)

	return v.Save()
}

// Get retrieves a single item by its unique key (Issuer or Issuer:Account).
func (v *Vault) Get(key string) (Item, bool) {
	item, ok := v.Items[key]
	return item, ok
}

// Find searches for items matching the query. It returns an exact match OR
// all items belonging to a namespace.
// Example: "github" returns ["github:personal", "github:work"].
func (v *Vault) Find(query string) []Item {
	var matches []Item

	prefix := query + ":"

	for key, item := range v.Items {
		if key == query || strings.HasPrefix(key, prefix) {
			matches = append(matches, item)
		}
	}

	slices.SortFunc(matches, func(a, b Item) int {
		return cmp.Compare(a.Label(), b.Label())
	})

	return matches
}

// List returns all items in the vault sorted by label.
func (v *Vault) List() []Item {
	items := make([]Item, 0, len(v.Items))
	for _, item := range v.Items {
		items = append(items, item)
	}

	slices.SortFunc(items, func(a, b Item) int {
		return cmp.Compare(a.Label(), b.Label())
	})

	return items
}

// SetPinned persists a preference through the normal vault revision check.
func (v *Vault) SetPinned(label string, pinned bool) error {
	old, ok := v.Items[label]
	if !ok {
		return ErrItemNotFound
	}
	updated := old
	updated.Pinned = pinned
	v.Items[label] = updated
	if err := v.Save(); err != nil {
		v.Items[label] = old
		return err
	}
	return nil
}
