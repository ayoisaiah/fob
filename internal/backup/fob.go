package backup

import (
	"encoding/json"
	"errors"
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
			Digits    *int      `json:"digits"`
			Period    *int      `json:"period"`
			PinOrder  int       `json:"pin_order"`
			CreatedAt time.Time `json:"created_at"`
		} `json:"items"`
	}
	if json.Unmarshal(data, &backup) != nil || backup.Version != 1 || backup.Items == nil {
		return nil, 0, errors.New("invalid fob JSON backup")
	}

	entries := make([]account.Entry, len(backup.Items))
	for i := range backup.Items {
		item := &backup.Items[i]
		entries[i] = account.Entry{
			Issuer:    item.Issuer,
			Account:   item.Account,
			Secret:    item.Secret,
			Algorithm: account.Algorithm(item.Algorithm),
			Digits:    optionalParam(item.Digits, account.DefaultDigits),
			Period:    optionalParam(item.Period, account.DefaultPeriod),
			PinOrder:  item.PinOrder,
			CreatedAt: item.CreatedAt,
		}
	}

	return entries, 0, nil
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
