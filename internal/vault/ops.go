package vault

import (
	"sort"
	"strings"
	"time"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/pkg/config"
)

var (
	errDuplicateSecret = &apperr.Error{
		Message: "An authenticator with this secret key already exists: %s",
	}

	errDuplicateAuth = &apperr.Error{
		Message: "Authenticator '%s' already exists. Use --force to overwrite.",
	}
)

func (v *Vault) Add(newCfg *config.NewOpts) error {
	key := newCfg.Label()

	if _, exists := v.Items[key]; exists && !newCfg.Force {
		return errDuplicateAuth.Fmt(key)
	}

	for existingKey, existingItem := range v.Items {
		if existingKey == key {
			continue
		}

		if newCfg.Secret == existingItem.Secret {
			return errDuplicateSecret.Fmt(existingItem.Label())
		}
	}

	v.Items[key] = Item{
		Issuer:    newCfg.Issuer,
		Account:   newCfg.Account,
		Secret:    newCfg.Secret,
		Digits:    newCfg.Digits,
		Period:    newCfg.Period,
		Type:      newCfg.Type,
		Algorithm: newCfg.Algorithm,
		CreatedAt: time.Now(),
	}

	return v.Save()
}

// Get retrieves a single item by its unique key (Name or Name:Account).
// It returns false if the item does not exist.
func (v *Vault) Get(key string) (Item, bool) {
	item, ok := v.Items[key]
	return item, ok
}

// Find searches for items matching the query. It returns an exact match OR
// all items belonging to a namespace.
// Example: "github" returns ["github:work", "github:personal"]
func (v *Vault) Find(query string) []Item {
	var matches []Item
	prefix := query + ":"

	for key, item := range v.Items {
		if key == query {
			matches = append(matches, item)
			continue
		}

		if strings.HasPrefix(key, prefix) {
			matches = append(matches, item)
		}
	}

	// Sort by name since Go maps are unordered
	sort.Slice(matches, func(i, j int) bool {
		return matches[i].Label() < matches[j].Label()
	})

	return matches
}

func (v *Vault) List() []Item {
	items := make([]Item, 0, len(v.Items))
	for _, item := range v.Items {
		items = append(items, item)
	}

	return items
}
