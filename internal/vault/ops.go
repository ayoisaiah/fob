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

// ImportResult summarizes the outcome of staging a batch of imported accounts.
type ImportResult struct {
	Imported   int
	Duplicates int
}

// StageImport checks the entire batch without writing or replacing existing accounts.
func (v *Vault) StageImport(entries []config.NewOpts) error {
	_, err := v.StageImportWithOptions(entries, false)
	return err
}

// StageImportWithOptions checks and stages a batch of imported accounts.
// When skipDuplicates is true, entries with an existing label or secret are skipped instead of failing.
func (v *Vault) StageImportWithOptions(
	entries []config.NewOpts,
	skipDuplicates bool,
) (ImportResult, error) {
	next := *v
	next.Items = maps.Clone(v.Items)

	var res ImportResult

	for i := range entries {
		entry := entries[i]

		entry.Force = false
		if _, exists := next.Items[entry.Label()]; exists {
			if skipDuplicates {
				res.Duplicates++
				continue
			}

			return ImportResult{}, fmt.Errorf("TOTP entry %d: duplicate account label", i+1)
		}

		if err := next.stage(&entry); err != nil {
			if skipDuplicates && isDuplicateError(err) {
				res.Duplicates++
				continue
			}

			return ImportResult{}, fmt.Errorf("TOTP entry %d: %w", i+1, err)
		}

		res.Imported++
	}

	v.Items = next.Items

	return res, nil
}

type duplicateError struct {
	err error
}

func (e duplicateError) Error() string { return e.err.Error() }
func (e duplicateError) Unwrap() error { return e.err }

func isDuplicateError(err error) bool {
	_, ok := errors.AsType[duplicateError](err)
	return ok
}

func (v *Vault) stage(newCfg *config.NewOpts) error {
	if err := config.ValidateLabelLength(newCfg.Issuer, newCfg.Account); err != nil {
		return err
	}

	if err := otp.ValidateParams(newCfg.Secret, newCfg.Period, newCfg.Digits); err != nil {
		return err
	}

	normalizedSecret := otp.NormalizeSecret(newCfg.Secret)
	key := newCfg.Label()

	if _, exists := v.Items[key]; exists && !newCfg.Force {
		return duplicateError{err: errDuplicateAuth.Fmt(key)}
	}

	for existingKey := range v.Items {
		if existingKey == key {
			continue
		}

		if normalizedSecret == otp.NormalizeSecret(v.Items[existingKey].Secret) {
			existingItem := v.Items[existingKey]
			return duplicateError{err: errDuplicateSecret.Fmt(existingItem.Label())}
		}
	}

	algo := newCfg.Algorithm
	if algo == "" {
		algo = config.AlgoSHA1
	}

	createdAt := newCfg.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now()
	}

	v.Items[key] = Item{
		Issuer:    newCfg.Issuer,
		Pinned:    v.Items[key].Pinned || newCfg.Pinned,
		PinOrder:  v.Items[key].PinOrder,
		Account:   newCfg.Account,
		Secret:    normalizedSecret,
		Digits:    newCfg.Digits,
		Period:    newCfg.Period,
		Type:      config.TypeTOTP,
		Algorithm: algo,
		CreatedAt: createdAt,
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

// Rename updates an item's issuer and account without modifying its secret or TOTP parameters.
func (v *Vault) Rename(oldKey, newIssuer, newAccount string) (Item, error) {
	oldItem, ok := v.Items[oldKey]
	if !ok {
		return Item{}, fmt.Errorf("%w: %s", ErrItemNotFound, oldKey)
	}

	updated := oldItem
	updated.Issuer = strings.TrimSpace(newIssuer)
	updated.Account = strings.TrimSpace(newAccount)

	if updated.Issuer == oldItem.Issuer && updated.Account == oldItem.Account {
		return oldItem, nil
	}

	return v.UpdateItem(oldKey, &updated)
}

// UpdateItem updates an existing item's editable fields, validates parameters,
// checks for duplicate labels or secrets, and saves atomically.
func (v *Vault) UpdateItem(oldKey string, updated *Item) (Item, error) {
	oldItem, ok := v.Items[oldKey]
	if !ok {
		return Item{}, fmt.Errorf("%w: %s", ErrItemNotFound, oldKey)
	}

	next := *updated
	next.Issuer = strings.TrimSpace(next.Issuer)
	next.Account = strings.TrimSpace(next.Account)

	if next.Issuer == "" {
		return Item{}, errors.New("issuer cannot be empty")
	}

	if err := config.ValidateLabelLength(next.Issuer, next.Account); err != nil {
		return Item{}, err
	}

	if next.Algorithm == "" {
		next.Algorithm = config.AlgoSHA1
	}

	if err := otp.ValidateParams(next.Secret, next.Period, next.Digits); err != nil {
		return Item{}, err
	}

	next.Secret = otp.NormalizeSecret(next.Secret)
	next.Type = config.TypeTOTP
	next.CreatedAt = oldItem.CreatedAt

	newKey := next.Label()
	if newKey != oldKey {
		if _, exists := v.Items[newKey]; exists {
			return Item{}, duplicateError{
				err: fmt.Errorf("authenticator '%s' already exists", newKey),
			}
		}
	}

	for existingKey := range v.Items {
		if existingKey == oldKey {
			continue
		}

		if next.Secret == otp.NormalizeSecret(v.Items[existingKey].Secret) {
			existingItem := v.Items[existingKey]
			return Item{}, duplicateError{err: errDuplicateSecret.Fmt(existingItem.Label())}
		}
	}

	if newKey != oldKey {
		delete(v.Items, oldKey)
	}

	v.Items[newKey] = next

	if err := v.Save(); err != nil {
		if newKey != oldKey {
			delete(v.Items, newKey)
		}

		v.Items[oldKey] = oldItem

		return Item{}, err
	}

	return next, nil
}

// ChangePassword rewraps the password slot with a new master password and fresh random salt.
// The vault data key and any other slots remain unchanged.
func (v *Vault) ChangePassword(newPassword string) error {
	if len(v.dek) != dekLen || len(v.slots) == 0 {
		return errors.New("vault encryption key is not initialized")
	}

	if newPassword == "" {
		return errors.New("password cannot be empty")
	}

	idx := slices.IndexFunc(v.slots, func(s Slot) bool {
		return s.Type == SlotTypePassword && v.passwordSlotID != nil && s.ID == *v.passwordSlotID
	})
	if idx < 0 {
		return errors.New("unlock with the current password before changing it")
	}

	oldSlot := v.slots[idx]

	newSalt, err := generateSalt()
	if err != nil {
		return err
	}

	newParams := defaultArgon2Params()

	kek := deriveArgon2idKey(newPassword, newSalt, newParams)
	defer clear(kek)

	nonce, wrapped, err := wrapDEK(v.dek, kek, v.fileID, oldSlot.ID, SlotTypePassword)
	if err != nil {
		return err
	}

	v.slots[idx] = Slot{
		Type:       SlotTypePassword,
		ID:         oldSlot.ID,
		KDFParams:  newParams,
		Salt:       newSalt,
		Nonce:      nonce,
		WrappedDEK: wrapped,
	}

	if err := v.Save(); err != nil {
		v.slots[idx] = oldSlot
		return err
	}

	return nil
}

// Get retrieves a single item by its unique key (Issuer or Issuer:Account).
func (v *Vault) Get(key string) (Item, bool) {
	item, ok := v.Items[key]
	return item, ok
}

// Find searches for items using exact tiered matching:
//  1. Exact label match (case-sensitive tie-break, then case-insensitive).
//  2. Exact issuer match (case-insensitive), returning all items for that issuer.
//
// Results are sorted by label. Returns nil when query is empty or nothing matches.
func (v *Vault) Find(query string) []Item {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}

	if exact, ok := v.Items[query]; ok {
		return []Item{exact}
	}

	var labelMatches, issuerMatches []Item

	for key := range v.Items {
		item := v.Items[key]
		if strings.EqualFold(key, query) {
			labelMatches = append(labelMatches, item)
		} else if strings.EqualFold(item.Issuer, query) {
			issuerMatches = append(issuerMatches, item)
		}
	}

	matches := labelMatches
	if len(matches) == 0 {
		matches = issuerMatches
	}

	if len(matches) == 0 {
		return nil
	}

	slices.SortFunc(matches, func(a, b Item) int {
		return cmp.Compare(a.Label(), b.Label())
	})

	return matches
}

// List returns all items in the vault sorted by label.
func (v *Vault) List() []Item {
	items := make([]Item, 0, len(v.Items))
	for key := range v.Items {
		items = append(items, v.Items[key])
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

	if !pinned {
		updated.PinOrder = 0
	} else if !old.Pinned {
		maxOrder := 0
		for key := range v.Items {
			if it := v.Items[key]; it.Pinned && it.PinOrder > maxOrder {
				maxOrder = it.PinOrder
			}
		}

		if maxOrder > 0 {
			updated.PinOrder = maxOrder + 1
		}
	}

	v.Items[label] = updated
	if err := v.Save(); err != nil {
		v.Items[label] = old
		return err
	}

	return nil
}

// SetPinOrder persists explicit 1-based positions for pinned items.
func (v *Vault) SetPinOrder(orderedLabels []string) error {
	prev := make(map[string]Item, len(orderedLabels))
	for i, label := range orderedLabels {
		it, ok := v.Items[label]
		if !ok || !it.Pinned {
			continue
		}

		prev[label] = it
		it.PinOrder = i + 1
		v.Items[label] = it
	}

	if err := v.Save(); err != nil {
		for label := range prev {
			v.Items[label] = prev[label]
		}

		return err
	}

	return nil
}
