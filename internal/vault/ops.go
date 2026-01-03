package vault

import (
	"fmt"
	"strings"
	"time"

	"github.com/ayoisaiah/fob/pkg/config"
)

func (v *Vault) Add(name, secret string) error {
	cfg := config.Get()

	name = strings.ToLower(strings.TrimSpace(name))

	if _, exists := v.Items[name]; exists {
		return fmt.Errorf("item '%s' already exists", name)
	}

	v.Items[name] = Item{
		Name:      name,
		Secret:    secret,
		Digits:    cfg.Digits,
		Period:    cfg.Period,
		Algorithm: cfg.Algorithm,
		CreatedAt: time.Now(),
	}

	return v.Save()
}

func (v *Vault) Get(name string) (Item, bool) {
	item, ok := v.Items[strings.ToLower(name)]
	return item, ok
}

func (v *Vault) List() []Item {
	items := make([]Item, 0, len(v.Items))
	for _, item := range v.Items {
		items = append(items, item)
	}
	return items
}
