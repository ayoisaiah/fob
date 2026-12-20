package vault

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ayoisaiah/fob/internal/account"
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

// ImportStatus classifies an entry when comparing an import batch against a vault.
type ImportStatus int

const (
	ImportStatusNew ImportStatus = iota
	ImportStatusDuplicate
	ImportStatusConflict
)

// ImportDiffEntry holds the comparison outcome for one normalized import entry.
type ImportDiffEntry struct {
	Label  string
	Reason string
	Status ImportStatus
}

// ImportDiff summarizes a vault-aware import preview without modifying the vault.
type ImportDiff struct {
	Entries    []ImportDiffEntry
	New        int
	Duplicates int
	Conflicts  int
}

// CompareImport validates entries and classifies each one against the vault's
// current contents as new, duplicate, or conflict without modifying the vault.
func (v *Vault) CompareImport(entries []account.Entry) (ImportDiff, error) {
	itemsByLabel := make(map[string]account.Entry, len(v.Items)+len(entries))
	labelsBySecret := make(map[string]string, len(v.Items)+len(entries))

	for label := range v.Items {
		item := v.Items[label]
		itemsByLabel[label] = item
		labelsBySecret[item.Secret] = item.Label()
	}

	diff := ImportDiff{
		Entries: make([]ImportDiffEntry, 0, len(entries)),
	}

	for i := range entries {
		entry := entries[i]
		if err := entry.Normalize(); err != nil {
			return ImportDiff{}, fmt.Errorf("TOTP entry %d: %w", i+1, err)
		}

		label := entry.Label()
		existing, labelExists := itemsByLabel[label]
		secretLabel, secretExists := labelsBySecret[entry.Secret]

		switch {
		case labelExists && existing.Secret == entry.Secret:
			diff.Duplicates++
			diff.Entries = append(diff.Entries, ImportDiffEntry{
				Label:  label,
				Reason: "Already exists",
				Status: ImportStatusDuplicate,
			})
		case labelExists:
			diff.Conflicts++
			diff.Entries = append(diff.Entries, ImportDiffEntry{
				Label:  label,
				Reason: "Same label, different secret",
				Status: ImportStatusConflict,
			})
		case secretExists:
			diff.Conflicts++
			diff.Entries = append(diff.Entries, ImportDiffEntry{
				Label:  label,
				Reason: "Same secret as " + secretLabel,
				Status: ImportStatusConflict,
			})
		default:
			diff.New++
			itemsByLabel[label] = entry
			labelsBySecret[entry.Secret] = label
			diff.Entries = append(diff.Entries, ImportDiffEntry{
				Label:  label,
				Reason: "New",
				Status: ImportStatusNew,
			})
		}
	}

	return diff, nil
}

// Add validates, normalizes, and stores a TOTP entry in the vault, then saves to disk.
//
//nolint:gocritic // Entry value avoids caller-side mutation and matches List/Get ergonomics.
func (v *Vault) Add(entry account.Entry, force bool) error {
	return v.update(func(items map[string]account.Entry, _ *[]Slot) error {
		return stageItem(items, &entry, force)
	})
}

// PreviewImport validates a batch of imported accounts without saving or modifying the vault.
func PreviewImport(entries []account.Entry, skipDuplicates bool) (ImportResult, error) {
	return stageImport(make(map[string]account.Entry), entries, skipDuplicates)
}

// Import checks and saves a batch of imported accounts in one vault update.
// When skipDuplicates is true, entries with an existing label or secret are skipped instead of failing.
func (v *Vault) Import(entries []account.Entry, skipDuplicates bool) (ImportResult, error) {
	var res ImportResult

	err := v.update(func(items map[string]account.Entry, _ *[]Slot) error {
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
	items map[string]account.Entry,
	entries []account.Entry,
	skipDuplicates bool,
) (ImportResult, error) {
	var res ImportResult

	for i := range entries {
		entry := entries[i]

		if err := entry.Normalize(); err != nil {
			return ImportResult{}, fmt.Errorf("TOTP entry %d: %w", i+1, err)
		}

		if _, exists := items[entry.Label()]; exists {
			if skipDuplicates {
				res.Duplicates++
				continue
			}

			return ImportResult{}, fmt.Errorf("TOTP entry %d: duplicate account label", i+1)
		}

		if err := stageItem(items, &entry, false); err != nil {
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

func stageItem(items map[string]account.Entry, entry *account.Entry, force bool) error {
	if err := entry.Normalize(); err != nil {
		return err
	}

	key := entry.Label()

	existing, exists := items[key]
	if exists && !force {
		return duplicateError{err: errDuplicateAuth(key)}
	}

	// Stored secrets are already normalized, so compare directly.
	for existingKey := range items {
		if existingKey == key {
			continue
		}

		if entry.Secret == items[existingKey].Secret {
			return duplicateError{err: errDuplicateSecret(items[existingKey].Label())}
		}
	}

	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}

	if existing.PinOrder > 0 {
		entry.PinOrder = existing.PinOrder
	}

	items[key] = *entry

	return nil
}

// Remove deletes an item by its exact key and saves the vault.
func (v *Vault) Remove(key string) error {
	return v.update(func(items map[string]account.Entry, _ *[]Slot) error {
		if _, exists := items[key]; !exists {
			return fmt.Errorf("%w: %s", ErrItemNotFound, key)
		}

		delete(items, key)

		return nil
	})
}

// Update updates an existing item's editable fields (including issuer/account renames),
// checks for duplicate labels or secrets, and saves atomically.
//
//nolint:gocritic // Entry value matches Add/List/Get ergonomics.
func (v *Vault) Update(oldKey string, updated account.Entry) (account.Entry, error) {
	var saved account.Entry

	err := v.update(func(items map[string]account.Entry, _ *[]Slot) error {
		oldItem, ok := items[oldKey]
		if !ok {
			return fmt.Errorf("%w: %s", ErrItemNotFound, oldKey)
		}

		if err := updated.Normalize(); err != nil {
			return err
		}

		updated.CreatedAt = oldItem.CreatedAt

		newKey := updated.Label()
		if newKey != oldKey {
			if _, exists := items[newKey]; exists {
				return duplicateError{
					err: fmt.Errorf("authenticator '%s' already exists", newKey),
				}
			}
		}

		// Stored secrets are already normalized, so compare directly.
		for existingKey := range items {
			if existingKey == oldKey {
				continue
			}

			if updated.Secret == items[existingKey].Secret {
				return duplicateError{err: errDuplicateSecret(items[existingKey].Label())}
			}
		}

		if newKey != oldKey {
			delete(items, oldKey)
		}

		items[newKey] = updated
		saved = updated

		return nil
	})
	if err != nil {
		return account.Entry{}, err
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

	return v.update(func(_ map[string]account.Entry, slots *[]Slot) error {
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
func (v *Vault) Get(key string) (account.Entry, bool) {
	item, ok := v.Items[key]
	return item, ok
}

// Find searches for items using exact tiered matching:
//  1. Exact label match (case-sensitive tie-break, then case-insensitive).
//  2. Exact issuer match (case-insensitive), returning all items for that issuer.
//
// Results are sorted by label. Returns nil when query is empty or nothing matches.
func (v *Vault) Find(query string) []account.Entry {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}

	if exact, ok := v.Items[query]; ok {
		return []account.Entry{exact}
	}

	var labelMatches, issuerMatches []account.Entry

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

	slices.SortFunc(matches, func(a, b account.Entry) int {
		return cmp.Compare(a.Label(), b.Label())
	})

	return matches
}

// List returns all items in the vault sorted by label.
func (v *Vault) List() []account.Entry {
	items := make([]account.Entry, 0, len(v.Items))
	for key := range v.Items {
		items = append(items, v.Items[key])
	}

	slices.SortFunc(items, func(a, b account.Entry) int {
		return cmp.Compare(a.Label(), b.Label())
	})

	return items
}

// SetPins replaces the pinned set and its 1-based display order in one save.
func (v *Vault) SetPins(orderedLabels []string) error {
	return v.update(func(items map[string]account.Entry, _ *[]Slot) error {
		seen := make(map[string]struct{}, len(orderedLabels))
		for _, label := range orderedLabels {
			if _, ok := items[label]; !ok {
				return fmt.Errorf("%w: %s", ErrItemNotFound, label)
			}

			seen[label] = struct{}{}
		}

		for label := range items {
			it := items[label]
			if _, pinned := seen[label]; !pinned && it.PinOrder != 0 {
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
			it.PinOrder = order
			items[label] = it
			order++
		}

		return nil
	})
}
