package vault

import (
	"fmt"
	"strings"
	"time"

	"github.com/ayoisaiah/fob/pkg/config"
)

func (v *Vault) Add(newCfg *config.NewOpts) error {
	if _, exists := v.Items[newCfg.Name]; exists {
		return fmt.Errorf("item '%s' already exists", newCfg.Name)
	}

	v.Items[newCfg.Name] = Item{
		Name:      newCfg.Name,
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
