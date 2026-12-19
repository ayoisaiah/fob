package backup

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/ayoisaiah/fob/internal/account"
)

var fobFormat = Format{
	Name: FormatFob,
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, int, error) {
		return parseFobBackup(data)
	},
	Write: formatFobBackup,
}

func parseFobBackup(data []byte) ([]account.Entry, int, error) {
	var envelope struct {
		Encrypted bool `json:"encrypted"`
	}
	if json.Unmarshal(data, &envelope) != nil {
		return nil, 0, errors.New("invalid fob JSON backup")
	}

	if envelope.Encrypted {
		return nil, 0, errors.New("unsupported encrypted fob JSON backup")
	}

	var backup struct {
		Version int `json:"version"`
		Items   []struct {
			Issuer    string    `json:"issuer"`
			Account   string    `json:"account"`
			Secret    string    `json:"secret"`
			Algorithm string    `json:"algorithm"`
			Type      string    `json:"type"`
			Digits    *int      `json:"digits"`
			Period    *int      `json:"period"`
			PinOrder  int       `json:"pin_order"`
			Pinned    bool      `json:"pinned"`
			CreatedAt time.Time `json:"created_at"`
		} `json:"items"`
	}
	if json.Unmarshal(data, &backup) != nil || backup.Version != 1 || backup.Items == nil {
		return nil, 0, errors.New("invalid fob JSON backup")
	}

	var filtered []account.Entry

	skipped := 0

	for i := range backup.Items {
		item := &backup.Items[i]
		if item.Type != "" && !strings.EqualFold(item.Type, "totp") {
			skipped++
			continue
		}

		pinOrder := item.PinOrder
		if pinOrder == 0 && item.Pinned {
			pinOrder = 1
		}

		filtered = append(filtered, account.Entry{
			Issuer:    item.Issuer,
			Account:   item.Account,
			Secret:    item.Secret,
			Algorithm: account.Algorithm(item.Algorithm),
			Digits:    optionalParam(item.Digits, account.DefaultDigits),
			Period:    optionalParam(item.Period, account.DefaultPeriod),
			PinOrder:  pinOrder,
			CreatedAt: item.CreatedAt,
		})
	}

	return filtered, skipped, nil
}

func formatFobBackup(entries []account.Entry) ([]byte, error) {
	type fobItem struct {
		CreatedAt time.Time         `json:"created_at,omitzero"`
		Issuer    string            `json:"issuer"`
		Account   string            `json:"account,omitempty"`
		Secret    string            `json:"secret"`
		Algorithm account.Algorithm `json:"algorithm"`
		Digits    int               `json:"digits"`
		Period    int               `json:"period"`
		PinOrder  int               `json:"pin_order,omitempty"`
	}

	items := make([]fobItem, len(entries))
	for i := range entries {
		e := &entries[i]
		items[i] = fobItem{
			Issuer:    e.Issuer,
			Account:   e.Account,
			Secret:    e.Secret,
			Algorithm: e.Algorithm,
			Digits:    e.Digits,
			Period:    e.Period,
			PinOrder:  e.PinOrder,
			CreatedAt: e.CreatedAt,
		}
	}

	out := struct {
		ExportedAt time.Time `json:"exported_at"`
		Items      []fobItem `json:"items"`
		Version    int       `json:"version"`
	}{
		Version:    1,
		ExportedAt: time.Now().UTC(),
		Items:      items,
	}

	return marshalIndentedJSON(out)
}
