package backup

import (
	"errors"
	"time"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/vaultfile"
)

var fobFormat = Format{
	Name:  FormatFob,
	Types: allOTPTypes,
	Parse: func(data []byte, password PasswordFunc) ([]account.Entry, []SkippedEntry, error) {
		if vaultfile.IsEncrypted(data) {
			entries, err := vaultfile.UnmarshalEncryptedBackup(data, password)
			return entries, nil, err
		}

		return parseFobBackup(data)
	},
	Write:   formatFobBackup,
	Encrypt: vaultfile.MarshalEncryptedBackup,
}

func parseFobBackup(data []byte) ([]account.Entry, []SkippedEntry, error) {
	var envelope struct {
		Encrypted bool `json:"encrypted"`
	}
	if unmarshalBackupJSON(data, &envelope) != nil {
		return nil, nil, errors.New("invalid fob JSON backup")
	}

	if envelope.Encrypted {
		return nil, nil, errors.New("unsupported encrypted fob JSON backup")
	}

	var backup struct {
		Items []struct {
			Digits *int `json:"digits"`
			Period *int `json:"period"`
			account.Entry
		} `json:"items"`
		Version int `json:"version"`
	}
	if unmarshalBackupJSON(data, &backup) != nil || backup.Version != 1 || backup.Items == nil {
		return nil, nil, errors.New("invalid fob JSON backup")
	}

	entries := make([]account.Entry, len(backup.Items))
	for i := range backup.Items {
		item := &backup.Items[i]
		entries[i] = item.Entry
		entries[i].ApplyDefaults()
		entries[i].Digits = optionalParam(item.Digits, entries[i].Digits)
		entries[i].Period = optionalParam(item.Period, entries[i].Period)
	}

	return entries, nil, nil
}

func formatFobBackup(entries []account.Entry) ([]byte, error) {
	out := struct {
		ExportedAt time.Time       `json:"exported_at"`
		Items      []account.Entry `json:"items"`
		Version    int             `json:"version"`
	}{
		Version:    1,
		ExportedAt: time.Now().UTC(),
		Items:      entries,
	}

	return marshalIndentedJSON(out)
}
