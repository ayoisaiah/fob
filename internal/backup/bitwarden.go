package backup

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

var bitwardenFormat = Format{
	Name:  FormatBitwarden,
	Types: allOTPTypes,
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, int, error) {
		return parseBitwardenBackup(data)
	},
	Write: formatBitwardenBackup,
}

func parseBitwardenBackup(data []byte) ([]account.Entry, int, error) {
	var backup struct {
		Items []struct {
			Login *struct {
				Username string `json:"username"`
				TOTP     string `json:"totp"`
			} `json:"login"`
			Name string `json:"name"`
			Type int    `json:"type"`
		} `json:"items"`
		Encrypted bool `json:"encrypted"`
	}
	if unmarshalBackupJSON(data, &backup) != nil {
		return nil, 0, errors.New("invalid Bitwarden JSON backup")
	}

	if backup.Encrypted {
		return nil, 0, errors.New("encrypted Bitwarden backups are not supported")
	}

	if backup.Items == nil {
		return nil, 0, errors.New("invalid Bitwarden JSON backup")
	}

	const bitwardenLoginType = 1

	var entries []account.Entry

	skipped := 0

	for i := range backup.Items {
		item := &backup.Items[i]
		if item.Type != bitwardenLoginType || item.Login == nil {
			continue
		}

		totp := strings.TrimSpace(item.Login.TOTP)
		if totp == "" {
			continue
		}

		if strings.HasPrefix(totp, "steam://") {
			skipped++
			continue
		}

		if strings.HasPrefix(totp, "otpauth://") {
			o, err := parseBackupURI(totp)
			if errors.Is(err, otpauth.ErrUnsupportedType) {
				skipped++
				continue
			}

			if err != nil {
				return nil, 0, fmt.Errorf("item %d: %w", i+1, err)
			}

			o.Issuer = cmp.Or(o.Issuer, strings.TrimSpace(item.Name))
			o.Account = cmp.Or(o.Account, strings.TrimSpace(item.Login.Username))
			entries = append(entries, *o)

			continue
		}

		entries = append(entries, account.Entry{
			Issuer:    strings.TrimSpace(item.Name),
			Account:   strings.TrimSpace(item.Login.Username),
			Secret:    totp,
			Digits:    account.DefaultDigits,
			Period:    account.DefaultPeriod,
			Algorithm: account.AlgoSHA1,
		})
	}

	return entries, skipped, nil
}

func formatBitwardenBackup(entries []account.Entry) ([]byte, error) {
	type bwLogin struct {
		Username string `json:"username,omitempty"`
		TOTP     string `json:"totp"`
	}

	type bwItem struct {
		Login bwLogin `json:"login"`
		ID    string  `json:"id"`
		Name  string  `json:"name"`
		Type  int     `json:"type"`
	}

	items := make([]bwItem, len(entries))
	for i := range entries {
		e := &entries[i]
		items[i] = bwItem{
			ID:   uuid.NewV4().String(),
			Type: 1,
			Name: e.Issuer,
			Login: bwLogin{
				Username: e.Account,
				TOTP:     otpauth.FormatURI(e),
			},
		}
	}

	out := struct {
		Items     []bwItem `json:"items"`
		Encrypted bool     `json:"encrypted"`
	}{
		Encrypted: false,
		Items:     items,
	}

	return marshalIndentedJSON(out)
}
