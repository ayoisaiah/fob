package vault

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/pkg/config"
)

var ErrItemNotFound = errors.New("authenticator not found in vault")

func errDuplicateSecret(label string) error {
	return fmt.Errorf("an authenticator with this secret key already exists: %s", label)
}

func errDuplicateAuth(label string) error {
	return fmt.Errorf("authenticator '%s' already exists; use --force to overwrite", label)
}

// ImportResult summarizes the outcome of importing a batch of accounts.
type ImportResult struct {
	Imported   int
	Duplicates int
}

// Add validates, normalizes, and stores a TOTP item in the vault, then saves to disk.
func (v *Vault) Add(newCfg *config.NewOpts) error {
	return v.update(func(items map[string]Item, _ *[]Slot) error {
		return stageItem(items, newCfg)
	})
}

// PreviewImport validates a batch of imported accounts without saving or modifying the vault.
func PreviewImport(entries []config.NewOpts, skipDuplicates bool) (ImportResult, error) {
	return stageImport(make(map[string]Item), entries, skipDuplicates)
}

// Import checks and saves a batch of imported accounts in one vault update.
// When skipDuplicates is true, entries with an existing label or secret are skipped instead of failing.
func (v *Vault) Import(entries []config.NewOpts, skipDuplicates bool) (ImportResult, error) {
	var res ImportResult

	err := v.update(func(items map[string]Item, _ *[]Slot) error {
		var err error

		res, err = stageImport(items, entries, skipDuplicates)

		return err
	})
	if err != nil {
		return ImportResult{}, err
	}

	return res, nil
}

func stageImport(
	items map[string]Item,
	entries []config.NewOpts,
	skipDuplicates bool,
) (ImportResult, error) {
	var res ImportResult

	for i := range entries {
		entry := entries[i]
		entry.Force = false

		if _, exists := items[entry.Label()]; exists {
			if skipDuplicates {
				res.Duplicates++
				continue
			}

			return ImportResult{}, fmt.Errorf("TOTP entry %d: duplicate account label", i+1)
		}

		if err := stageItem(items, &entry); err != nil {
			if skipDuplicates && isDuplicateError(err) {
				res.Duplicates++
				continue
			}

			return ImportResult{}, fmt.Errorf("TOTP entry %d: %w", i+1, err)
		}

		res.Imported++
	}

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

func stageItem(items map[string]Item, newCfg *config.NewOpts) error {
	if err := config.ValidateLabelLength(newCfg.Issuer, newCfg.Account); err != nil {
		return err
	}

	if err := otp.ValidateParams(newCfg.Secret, newCfg.Period, newCfg.Digits); err != nil {
		return err
	}

	normalizedSecret := otp.NormalizeSecret(newCfg.Secret)
	key := newCfg.Label()

	if _, exists := items[key]; exists && !newCfg.Force {
		return duplicateError{err: errDuplicateAuth(key)}
	}

	for existingKey := range items {
		if existingKey == key {
			continue
		}

		if normalizedSecret == otp.NormalizeSecret(items[existingKey].Secret) {
			existingItem := items[existingKey]
			return duplicateError{err: errDuplicateSecret(existingItem.Label())}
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

	items[key] = Item{
		Issuer:    newCfg.Issuer,
		Pinned:    items[key].Pinned || newCfg.Pinned,
		PinOrder:  items[key].PinOrder,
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
	return v.update(func(items map[string]Item, _ *[]Slot) error {
		if _, exists := items[key]; !exists {
			return fmt.Errorf("%w: %s", ErrItemNotFound, key)
		}

		delete(items, key)

		return nil
	})
}

// Update updates an existing item's editable fields (including issuer/account renames),
// checks for duplicate labels or secrets, and saves atomically.
func (v *Vault) Update(oldKey string, updated *Item) (Item, error) {
	var saved Item

	err := v.update(func(items map[string]Item, _ *[]Slot) error {
		oldItem, ok := items[oldKey]
		if !ok {
			return fmt.Errorf("%w: %s", ErrItemNotFound, oldKey)
		}

		next := *updated
		next.Issuer = strings.TrimSpace(next.Issuer)
		next.Account = strings.TrimSpace(next.Account)

		if next.Issuer == "" {
			return errors.New("issuer cannot be empty")
		}

		if err := config.ValidateLabelLength(next.Issuer, next.Account); err != nil {
			return err
		}

		if next.Algorithm == "" {
			next.Algorithm = config.AlgoSHA1
		}

		if err := otp.ValidateParams(next.Secret, next.Period, next.Digits); err != nil {
			return err
		}

		next.Secret = otp.NormalizeSecret(next.Secret)
		next.Type = config.TypeTOTP
		next.CreatedAt = oldItem.CreatedAt

		newKey := next.Label()
		if newKey != oldKey {
			if _, exists := items[newKey]; exists {
				return duplicateError{
					err: fmt.Errorf("authenticator '%s' already exists", newKey),
				}
			}
		}

		for existingKey := range items {
			if existingKey == oldKey {
				continue
			}

			if next.Secret == otp.NormalizeSecret(items[existingKey].Secret) {
				existingItem := items[existingKey]
				return duplicateError{err: errDuplicateSecret(existingItem.Label())}
			}
		}

		if newKey != oldKey {
			delete(items, oldKey)
		}

		items[newKey] = next
		saved = next

		return nil
	})
	if err != nil {
		return Item{}, err
	}

	return saved, nil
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

	return v.update(func(_ map[string]Item, slots *[]Slot) error {
		idx := slices.IndexFunc(*slots, func(s Slot) bool {
			return s.Type == SlotTypePassword && v.passwordSlotID != nil &&
				s.ID == *v.passwordSlotID
		})
		if idx < 0 {
			return errors.New("unlock with the current password before changing it")
		}

		oldSlot := (*slots)[idx]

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

		(*slots)[idx] = Slot{
			Type:       SlotTypePassword,
			ID:         oldSlot.ID,
			KDFParams:  newParams,
			Salt:       newSalt,
			Nonce:      nonce,
			WrappedDEK: wrapped,
		}

		return nil
	})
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

// SetPins replaces the pinned set and its 1-based display order in one save.
func (v *Vault) SetPins(orderedLabels []string) error {
	return v.update(func(items map[string]Item, _ *[]Slot) error {
		seen := make(map[string]struct{}, len(orderedLabels))
		for _, label := range orderedLabels {
			if _, ok := items[label]; !ok {
				return fmt.Errorf("%w: %s", ErrItemNotFound, label)
			}

			seen[label] = struct{}{}
		}

		for label := range items {
			it := items[label]
			if _, pinned := seen[label]; !pinned && (it.Pinned || it.PinOrder != 0) {
				it.Pinned = false
				it.PinOrder = 0
				items[label] = it
			}
		}

		order := 1
		applied := make(map[string]struct{}, len(seen))

		for _, label := range orderedLabels {
			if _, dup := applied[label]; dup {
				continue
			}

			applied[label] = struct{}{}

			it := items[label]
			it.Pinned = true
			it.PinOrder = order
			items[label] = it
			order++
		}

		return nil
	})
}
