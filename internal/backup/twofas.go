package backup

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"
)

var twoFASFormat = Format{
	Name:    Format2FAS,
	Aliases: []string{"twofas"},
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, int, error) {
		return parse2FASBackup(data)
	},
	Write: format2FASBackup,
}

func parse2FASBackup(data []byte) ([]account.Entry, int, error) {
	//nolint:tagliatelle // 2FAS uses camelCase keys.
	var backup struct {
		ServicesEncrypted string `json:"servicesEncrypted"`
		Services          []struct {
			Name   string `json:"name"`
			Secret string `json:"secret"`
			OTP    struct {
				Account   string `json:"account"`
				Issuer    string `json:"issuer"`
				Digits    *int   `json:"digits"`
				Period    *int   `json:"period"`
				Algorithm string `json:"algorithm"`
				TokenType string `json:"tokenType"`
			} `json:"otp"`
		} `json:"services"`
	}
	if json.Unmarshal(data, &backup) != nil {
		return nil, 0, errors.New("invalid 2FAS JSON backup")
	}

	if backup.ServicesEncrypted != "" {
		return nil, 0, errors.New("encrypted 2FAS backups are not supported")
	}

	if backup.Services == nil {
		return nil, 0, errors.New("invalid 2FAS JSON backup")
	}

	var entries []account.Entry

	skipped := 0

	for i, s := range backup.Services {
		if s.OTP.TokenType != "" && !strings.EqualFold(s.OTP.TokenType, "TOTP") {
			skipped++
			continue
		}

		var algo account.Algorithm

		if s.OTP.Algorithm != "" {
			var err error

			algo, err = account.ParseAlgorithm(s.OTP.Algorithm)
			if err != nil {
				return nil, 0, fmt.Errorf("entry %d: %w", i+1, err)
			}
		}

		entries = append(entries, account.Entry{
			Issuer:    cmp.Or(strings.TrimSpace(s.OTP.Issuer), strings.TrimSpace(s.Name)),
			Account:   strings.TrimSpace(s.OTP.Account),
			Secret:    s.Secret,
			Algorithm: algo,
			Digits:    optionalParam(s.OTP.Digits, account.DefaultDigits),
			Period:    optionalParam(s.OTP.Period, account.DefaultPeriod),
		})
	}

	return entries, skipped, nil
}

func format2FASBackup(entries []account.Entry) ([]byte, error) {
	//nolint:tagliatelle // 2FAS uses camelCase keys.
	type twoFASOTP struct {
		Label     string `json:"label"`
		Account   string `json:"account,omitempty"`
		Issuer    string `json:"issuer"`
		Algorithm string `json:"algorithm"`
		TokenType string `json:"tokenType"`
		Digits    int    `json:"digits"`
		Period    int    `json:"period"`
	}

	type twoFASService struct {
		Name   string    `json:"name"`
		Secret string    `json:"secret"`
		OTP    twoFASOTP `json:"otp"`
	}

	services := make([]twoFASService, len(entries))
	for i := range entries {
		e := &entries[i]
		services[i] = twoFASService{
			Name:   e.Issuer,
			Secret: e.Secret,
			OTP: twoFASOTP{
				Label:     e.Label(),
				Account:   e.Account,
				Issuer:    e.Issuer,
				Digits:    e.Digits,
				Period:    e.Period,
				Algorithm: string(e.Algorithm),
				TokenType: totpType,
			},
		}
	}

	const twoFASSchemaVersion = 4

	//nolint:tagliatelle // 2FAS uses camelCase keys.
	out := struct {
		AppOrigin     string          `json:"appOrigin"`
		Services      []twoFASService `json:"services"`
		SchemaVersion int             `json:"schemaVersion"`
	}{
		Services:      services,
		SchemaVersion: twoFASSchemaVersion,
		AppOrigin:     "fob",
	}

	return marshalIndentedJSON(out)
}
