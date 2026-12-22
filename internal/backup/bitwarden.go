package backup

import (
	"errors"
	"strings"
	"uuid"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

var bitwardenFormat = Format{
	Name:  FormatBitwarden,
	Types: []account.Type{account.TypeTOTP, account.TypeSteam},
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, []SkippedEntry, error) {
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

func parseBitwardenBackup(data []byte) ([]account.Entry, []SkippedEntry, error) {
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
		return nil, nil, errors.New("invalid Bitwarden JSON backup")
	}

	if backup.Encrypted {
		return nil, nil, errors.New("encrypted Bitwarden backups are not supported")
	}

	if backup.Items == nil {
		return nil, nil, errors.New("invalid Bitwarden JSON backup")
	}

	const bitwardenLoginType = 1

	var (
		entries []account.Entry
		skipped []SkippedEntry
	)

	for i := range backup.Items {
		item := &backup.Items[i]
		if item.Type != bitwardenLoginType || item.Login == nil {
			continue
		}

		totp := strings.TrimSpace(item.Login.TOTP)
		if totp == "" {
			continue
		}

		title := strings.TrimSpace(item.Name)
		username := strings.TrimSpace(item.Login.Username)

		entry, skip, err := parseTOTPValue(totp, title, username)
		if err != nil {
			skipped = append(skipped, SkippedEntry{
				Name:   entryName(title, username, i+1),
				Reason: err.Error(),
			})
			continue
		}

		if skip {
			skipped = append(skipped, SkippedEntry{
				Name:   entryName(title, username, i+1),
				Reason: "unsupported OTP type",
			})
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
