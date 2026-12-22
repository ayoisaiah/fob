package backup

import (
	"errors"
	"fmt"
	"strings"
	"uuid"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

var bitwardenFormat = Format{
	Name:  FormatBitwarden,
	Types: []account.Type{account.TypeTOTP, account.TypeSteam},
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, int, error) {
		return parseBitwardenBackup(data)
	},
	Write:       formatBitwardenBackup,
	checkExport: checkBitwardenExport,
}

func checkBitwardenExport(e *account.Entry) error {
	if e.EffectiveType() != account.TypeSteam {
		return nil
	}

	return checkDefaultSettings(e)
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

		entry, skip, err := parseTOTPValue(
			totp,
			strings.TrimSpace(item.Name),
			strings.TrimSpace(item.Login.Username),
		)
		if err != nil {
			return nil, 0, fmt.Errorf("item %d: %w", i+1, err)
		}

		if skip {
			skipped++
			continue
		}

		entries = append(entries, entry)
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

		totp := otpauth.FormatURI(e)
		if e.EffectiveType() == account.TypeSteam {
			totp = "steam://" + e.Secret
		}

		items[i] = bwItem{
			ID:   uuid.NewV4().String(),
			Type: 1,
			Name: e.Issuer,
			Login: bwLogin{
				Username: e.Account,
				TOTP:     totp,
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
