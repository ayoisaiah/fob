package vault

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/vaultfile"
)

var (
	ErrItemNotFound = errors.New("authenticator not found in vault")
	ErrImportStrict = errors.New(
		"strict import aborted because entries would be left out or renamed",
	)
)

func errDuplicateSecret(label string) error {
	return fmt.Errorf("an authenticator with this secret key already exists: %s", label)
}

func errDuplicateAuth(label string) error {
	return fmt.Errorf("authenticator '%s' already exists; use --force to overwrite", label)
}

const renameReason = "same name, different secret"

// RenamedEntry records an entry imported under a new label because its
// original label was already used by a different secret.
type RenamedEntry struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason"`
}

// SkippedEntry records an entry left out during import.
type SkippedEntry struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// ImportResult summarizes the outcome of importing a batch of accounts.
type ImportResult struct {
	Renamed    []RenamedEntry
	Skipped    []SkippedEntry
	Imported   int
	Duplicates int
}

// ImportStatus classifies an entry when comparing an import batch against a vault.
type ImportStatus int

const (
	ImportStatusNew ImportStatus = iota
	ImportStatusDuplicate
	ImportStatusRenamed
)

// ImportDiffEntry holds the comparison outcome for one normalized import entry.
type ImportDiffEntry struct {
	Label    string
	NewLabel string
	Reason   string
	Status   ImportStatus
}

// ImportDiff summarizes a vault-aware import preview without modifying the vault.
type ImportDiff struct {
	Entries    []ImportDiffEntry
	Renamed    []RenamedEntry
	Skipped    []SkippedEntry
	New        int
	Duplicates int
}

type matchKind int

const (
	matchNew       matchKind = iota
	matchDuplicate           // secret already exists under any label
	matchRename              // same label with a different secret
)

type batchIndex struct {
	byLabel  map[string]account.Entry
	bySecret map[string]string // secret -> lexicographically smallest label
}

func newBatchIndex(items map[string]account.Entry, extra int) *batchIndex {
	idx := &batchIndex{
		byLabel:  make(map[string]account.Entry, len(items)+extra),
		bySecret: make(map[string]string, len(items)+extra),
	}

	for key := range items {
		item := items[key]
		idx.byLabel[key] = item
		idx.recordSecret(item.Secret, item.Label())
	}

	return idx
}

func (idx *batchIndex) add(label string, entry *account.Entry) {
	idx.byLabel[label] = *entry
	idx.recordSecret(entry.Secret, entry.Label())
}

func (idx *batchIndex) recordSecret(secret, label string) {
	if cur, exists := idx.bySecret[secret]; !exists || label < cur {
		idx.bySecret[secret] = label
	}
}

func (idx *batchIndex) classify(entry *account.Entry) (kind matchKind, duplicateLabel string) {
	if secretLabel, secretExists := idx.bySecret[entry.Secret]; secretExists {
		return matchDuplicate, secretLabel
	}

	if _, labelExists := idx.byLabel[entry.Label()]; labelExists {
		return matchRename, ""
	}

	return matchNew, ""
}

func nextFreeEntry(idx *batchIndex, entry *account.Entry) account.Entry {
	base := *entry

	for n := 2; ; n++ {
		candidate := base
		if base.Account == "" {
			candidate.Account = strconv.Itoa(n)
		} else {
			candidate.Account = fmt.Sprintf("%s (%d)", base.Account, n)
		}

		if _, exists := idx.byLabel[candidate.Label()]; !exists {
			return candidate
		}
	}
}

func stripControl(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}

		return r
	}, s)
}

func safeEntryName(entry *account.Entry, index int) string {
	issuer := strings.TrimSpace(stripControl(entry.Issuer))
	acct := strings.TrimSpace(stripControl(entry.Account))

	switch {
	case issuer != "" && acct != "":
		return issuer + ":" + acct
	case issuer != "":
		return issuer
	case acct != "":
		return acct
	default:
		return fmt.Sprintf("entry %d", index)
	}
}

// CompareImport validates entries and classifies each one against the vault's
// current contents as new, duplicate, renamed, or skipped without modifying the vault.
func (v *Vault) CompareImport(entries []account.Entry) (ImportDiff, error) {
	idx := newBatchIndex(v.Items, len(entries))
	diff := ImportDiff{
		Entries: make([]ImportDiffEntry, 0, len(entries)),
	}

	for i := range entries {
		entry := entries[i]
		if err := entry.Normalize(); err != nil {
			diff.Skipped = append(diff.Skipped, SkippedEntry{
				Name:   safeEntryName(&entry, i+1),
				Reason: err.Error(),
			})

			continue
		}

		label := entry.Label()
		kind, secretLabel := idx.classify(&entry)

		switch kind {
		case matchDuplicate:
			diff.Duplicates++

			reason := "Already exists"
			if secretLabel != "" && secretLabel != label {
				reason = "Same secret as " + secretLabel
			}

			diff.Entries = append(diff.Entries, ImportDiffEntry{
				Label:  label,
				Reason: reason,
				Status: ImportStatusDuplicate,
			})
		case matchRename:
			candidate := nextFreeEntry(idx, &entry)
			newLabel := candidate.Label()

			diff.New++
			diff.Renamed = append(diff.Renamed, RenamedEntry{
				From:   label,
				To:     newLabel,
				Reason: renameReason,
			})

			idx.add(newLabel, &candidate)
			diff.Entries = append(diff.Entries, ImportDiffEntry{
				Label:    label,
				NewLabel: newLabel,
				Reason:   renameReason,
				Status:   ImportStatusRenamed,
			})
		case matchNew:
			diff.New++

			idx.add(label, &entry)
			diff.Entries = append(diff.Entries, ImportDiffEntry{
				Label:  label,
				Reason: "New",
				Status: ImportStatusNew,
			})
		}
	}

	return diff, nil
}

// Add validates, normalizes, and stores an OTP entry in the vault, then saves to disk.
//
//nolint:gocritic // Entry value avoids caller-side mutation and matches List/Get ergonomics.
func (v *Vault) Add(entry account.Entry, force bool) error {
	return v.update(func(items map[string]account.Entry, _ *[]vaultfile.Slot) error {
		return stageItem(items, &entry, force)
	})
}

// AddBatch validates, normalizes, and stores every entry in one atomic vault update,
// failing without modifying the vault if any label or secret already exists.
// Pinned entries are numbered after the destination vault's existing pins,
// preserving their relative order.
func (v *Vault) AddBatch(entries []account.Entry) error {
	return v.update(func(items map[string]account.Entry, _ *[]vaultfile.Slot) error {
		nextPin := maxPinOrder(items)

		var pins []string

		for i := range entries {
			if err := stageItem(items, &entries[i], false); err != nil {
				return err
			}

			if entries[i].IsPinned() {
				pins = append(pins, entries[i].Label())
			}
		}

		renumberPins(items, pins, nextPin)

		return nil
	})
}

// PreviewImport validates a batch of imported accounts without saving or modifying the vault.
func PreviewImport(entries []account.Entry) (ImportResult, error) {
	return stageImport(make(map[string]account.Entry), entries)
}

// Import checks and saves a batch of imported accounts in one vault update.
// Entries whose secret already exists are skipped as duplicates; entries whose label
// collides with a different secret are renamed. When strict is true, nothing is saved
// if any entry would be left out or renamed.
func (v *Vault) Import(entries []account.Entry, strict bool) (ImportResult, error) {
	var res ImportResult

	err := v.update(func(items map[string]account.Entry, _ *[]vaultfile.Slot) error {
		var err error

		res, err = stageImport(items, entries)
		if err != nil {
			return err
		}

		if strict && (len(res.Renamed) > 0 || len(res.Skipped) > 0) {
			return ErrImportStrict
		}

		return nil
	})
	if err != nil {
		return res, err
	}

	return res, nil
}

func maxPinOrder(items map[string]account.Entry) int {
	nextPin := 0
	for k := range items {
		if items[k].PinOrder > nextPin {
			nextPin = items[k].PinOrder
		}
	}

	return nextPin
}

// renumberPins preserves source positions independently of input order, breaking ties by input order.
func renumberPins(items map[string]account.Entry, pins []string, nextPin int) {
	slices.SortStableFunc(pins, func(a, b string) int {
		return cmp.Compare(items[a].PinOrder, items[b].PinOrder)
	})

	for _, label := range pins {
		nextPin++
		entry := items[label]
		entry.PinOrder = nextPin
		items[label] = entry
	}
}

func stageImport(
	items map[string]account.Entry,
	entries []account.Entry,
) (ImportResult, error) {
	idx := newBatchIndex(items, len(entries))
	nextPin := maxPinOrder(items)

	var (
		res  ImportResult
		pins []string
	)

	for i := range entries {
		entry := entries[i]

		if err := entry.Normalize(); err != nil {
			res.Skipped = append(res.Skipped, SkippedEntry{
				Name:   safeEntryName(&entry, i+1),
				Reason: err.Error(),
			})

			continue
		}

		origLabel := entry.Label()
		kind, _ := idx.classify(&entry)

		switch kind {
		case matchDuplicate:
			res.Duplicates++
			continue
		case matchRename:
			candidate := nextFreeEntry(idx, &entry)
			res.Renamed = append(res.Renamed, RenamedEntry{
				From:   origLabel,
				To:     candidate.Label(),
				Reason: renameReason,
			})
			entry = candidate
		case matchNew:
		}

		if entry.CreatedAt.IsZero() {
			entry.CreatedAt = time.Now()
		}

		label := entry.Label()
		if entry.IsPinned() {
			pins = append(pins, label)
		}

		items[label] = entry
		idx.add(label, &entry)

		res.Imported++
	}

	renumberPins(items, pins, nextPin)

	return res, nil
}

func stageItem(items map[string]account.Entry, entry *account.Entry, force bool) error {
	if err := entry.Normalize(); err != nil {
		return err
	}

	key := entry.Label()

	existing, exists := items[key]
	if exists && !force {
		return errDuplicateAuth(key)
	}

	// Stored secrets are already normalized, so compare directly.
	for existingKey := range items {
		if existingKey == key {
			continue
		}

		if entry.Secret == items[existingKey].Secret {
			return errDuplicateSecret(items[existingKey].Label())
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
	return v.RemoveBatch([]string{key})
}

// RemoveBatch deletes all specified items in a single vault update.
// An empty slice is a no-op; any missing or repeated label aborts the batch.
func (v *Vault) RemoveBatch(labels []string) error {
	if len(labels) == 0 {
		return nil
	}

	return v.update(func(items map[string]account.Entry, _ *[]vaultfile.Slot) error {
		seen := make(map[string]struct{}, len(labels))
		for _, label := range labels {
			if _, dup := seen[label]; dup {
				return fmt.Errorf("duplicate authenticator in batch removal: %s", label)
			}

			if _, exists := items[label]; !exists {
				return fmt.Errorf("%w: %s", ErrItemNotFound, label)
			}

			seen[label] = struct{}{}
		}

		for _, label := range labels {
			delete(items, label)
		}

		return nil
	})
}

// Update updates an existing item's editable fields (including issuer/account renames),
// checks for duplicate labels or secrets, and saves atomically.
//
//nolint:gocritic // Entry value matches Add/List/Get ergonomics.
func (v *Vault) Update(oldKey string, updated account.Entry) (account.Entry, error) {
	var saved account.Entry

	err := v.update(func(items map[string]account.Entry, _ *[]vaultfile.Slot) error {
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
				return fmt.Errorf("authenticator '%s' already exists", newKey)
			}
		}

		// Stored secrets are already normalized, so compare directly.
		for existingKey := range items {
			if existingKey == oldKey {
				continue
			}

			if updated.Secret == items[existingKey].Secret {
				return errDuplicateSecret(items[existingKey].Label())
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

// PasswordChangeResult summarizes what ChangePassword did to keychain slots.
type PasswordChangeResult struct {
	Warning      error
	RemovedSlots int
	KeychainKept bool
}

// ChangePassword generates a new data encryption key, re-encrypts the vault with it,
// and wraps it with a new password slot. If this machine has a working keychain slot,
// a new keychain credential is stored under a new slot ID and the old credential is
// deleted after the save succeeds. All other keychain slots are removed.
func (v *Vault) ChangePassword(newPassword string, kc Keychain) (PasswordChangeResult, error) {
	var res PasswordChangeResult

	if len(v.dek) != vaultfile.DEKLen || len(v.slots) == 0 {
		return res, errors.New("vault encryption key is not initialized")
	}

	if newPassword == "" {
		return res, errors.New("password cannot be empty")
	}

	if !v.unlockedWithPassword || slices.IndexFunc(v.slots, func(s vaultfile.Slot) bool {
		return s.Type == vaultfile.SlotTypePassword
	}) < 0 {
		return res, errors.New("unlock with the current password before changing it")
	}

	totalKCSlots := 0

	for i := range v.slots {
		if v.slots[i].Type == vaultfile.SlotTypeKeychain {
			totalKCSlots++
		}
	}

	// Step 1: only touch the keychain when the vault actually has keychain slots.
	var (
		localKeys map[[vaultfile.IDLen]byte]string
		warnErr   error
	)

	if totalKCSlots > 0 {
		var err error

		localKeys, err = v.localKeys(kc)
		if err != nil {
			warnErr = fmt.Errorf("could not reach keychain: %w", err)
			localKeys = nil
		}
	}

	// Step 2: generate a new data key and password slot.
	newDEK, err := vaultfile.GenerateRandomBytes(vaultfile.DEKLen, "data key")
	if err != nil {
		return res, err
	}

	pwSlot, err := vaultfile.NewPasswordSlot(
		v.fileID,
		newDEK,
		newPassword,
		vaultfile.DefaultArgon2Params(),
	)
	if err != nil {
		clear(newDEK)
		return res, err
	}

	newSlots := []vaultfile.Slot{pwSlot}

	// Step 3: if this machine had a working keychain slot, store a new credential.
	var newKCAccount string

	if len(localKeys) > 0 {
		kcSlot, acct, err := createKeychainSlot(kc, v.fileID, newDEK)
		if err != nil {
			warnErr = errors.Join(warnErr, fmt.Errorf("could not update keychain: %w", err))
		} else {
			newSlots = append(newSlots, kcSlot)
			newKCAccount = acct
			res.KeychainKept = true
		}
	}

	if res.KeychainKept {
		res.RemovedSlots = totalKCSlots - len(localKeys)
	} else {
		res.RemovedSlots = totalKCSlots
	}

	// Step 4: save the vault with only the new slots and new data key.
	if err := v.save(v.Items, newSlots, newDEK); err != nil {
		clear(newDEK)

		if newKCAccount != "" {
			return PasswordChangeResult{}, errors.Join(err, deleteKeychainKey(kc, newKCAccount))
		}

		return PasswordChangeResult{}, err
	}

	// Step 5: replace the key in memory and clear the old one.
	clear(v.dek)
	v.dek = newDEK
	v.slots = newSlots

	// The saved vault no longer uses these credentials, even if replacement failed.
	for _, acct := range localKeys {
		warnErr = errors.Join(warnErr, deleteKeychainKey(kc, acct))
	}

	res.Warning = warnErr

	return res, nil
}

// IncrementCounter advances an HOTP entry's counter by 1 and persists the vault.
// It returns the updated entry.
func (v *Vault) IncrementCounter(key string) (account.Entry, error) {
	var updated account.Entry

	err := v.update(func(items map[string]account.Entry, _ *[]vaultfile.Slot) error {
		item, ok := items[key]
		if !ok {
			return fmt.Errorf("%w: %s", ErrItemNotFound, key)
		}

		if item.EffectiveType() != account.TypeHOTP {
			return fmt.Errorf("authenticator '%s' is not an HOTP entry", key)
		}

		item.Counter++
		items[key] = item
		updated = item

		return nil
	})
	if err != nil {
		return account.Entry{}, err
	}

	return updated, nil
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
	return slices.SortedFunc(maps.Values(v.Items), func(a, b account.Entry) int {
		return cmp.Compare(a.Label(), b.Label())
	})
}

// SetPins replaces the pinned set and its 1-based display order in one save.
func (v *Vault) SetPins(orderedLabels []string) error {
	return v.update(func(items map[string]account.Entry, _ *[]vaultfile.Slot) error {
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
