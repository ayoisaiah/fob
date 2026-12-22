package backup

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otp"
)

var twoFASFormat = Format{
	Name:       Format2FAS,
	Aliases:    []string{"twofas"},
	Types:      totpHOTPSteamTypes,
	MaxCounter: math.MaxInt32,
	checkExport: func(e *account.Entry) error {
		if e.EffectiveType() == account.TypeSteam && e.Digits != otp.SteamDigits {
			return fmt.Errorf("%s uses %d Steam characters", Format2FAS, otp.SteamDigits)
		}

		return nil
	},
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, []SkippedEntry, error) {
		return parse2FASBackup(data)
	},
	Write: format2FASBackup,
}

func parse2FASBackup(data []byte) ([]account.Entry, []SkippedEntry, error) {
	//nolint:tagliatelle // 2FAS uses camelCase keys.
	var backup struct {
		ServicesEncrypted string `json:"servicesEncrypted"`
		Services          []struct {
			Name   string `json:"name"`
			Secret string `json:"secret"`
			OTP    struct {
				Account   string  `json:"account"`
				Issuer    string  `json:"issuer"`
				Counter   *uint64 `json:"counter"`
				Digits    *int    `json:"digits"`
				Period    *int    `json:"period"`
				Algorithm string  `json:"algorithm"`
				TokenType string  `json:"tokenType"`
			} `json:"otp"`
		} `json:"services"`
	}
	if unmarshalBackupJSON(data, &backup) != nil {
		return nil, nil, errors.New("invalid 2FAS JSON backup")
	}

	if backup.ServicesEncrypted != "" {
		return nil, nil, errors.New("encrypted 2FAS backups are not supported")
	}

	if backup.Services == nil {
		return nil, nil, errors.New("invalid 2FAS JSON backup")
	}

	var (
		entries []account.Entry
		skipped []SkippedEntry
	)

	for i, s := range backup.Services {
		issuer := cmp.Or(strings.TrimSpace(s.OTP.Issuer), strings.TrimSpace(s.Name))
		accountName := strings.TrimSpace(s.OTP.Account)
		name := entryName(issuer, accountName, i+1)

		typ, reason := parseBackupType(totpHOTPSteamTypes, s.OTP.TokenType, s.OTP.Counter)
		if reason != "" {
			skipped = append(skipped, SkippedEntry{Name: name, Reason: reason})
			continue
		}

		var algo account.Algorithm

		if s.OTP.Algorithm != "" {
			var err error

			algo, err = account.ParseAlgorithm(s.OTP.Algorithm)
			if err != nil {
				skipped = append(skipped, SkippedEntry{Name: name, Reason: err.Error()})
				continue
			}
		}

		entry := account.Entry{
			Type:      typ,
			Issuer:    issuer,
			Account:   accountName,
			Secret:    s.Secret,
			Algorithm: algo,
		}
		applyBackupSettings(&entry, s.OTP.Digits, s.OTP.Period, s.OTP.Counter)
		entries = append(entries, entry)
	}

	return entries, skipped, nil
}

func format2FASBackup(entries []account.Entry) ([]byte, error) {
	//nolint:tagliatelle // 2FAS uses camelCase keys.
	type twoFASOTP struct {
		Counter   *uint64 `json:"counter,omitempty"`
		Label     string  `json:"label"`
		Account   string  `json:"account,omitempty"`
		Issuer    string  `json:"issuer"`
		Algorithm string  `json:"algorithm"`
		TokenType string  `json:"tokenType"`
		Digits    int     `json:"digits"`
		Period    int     `json:"period,omitzero"`
	}

	//nolint:tagliatelle // 2FAS uses camelCase keys.
	type twoFASService struct {
		Name      string    `json:"name"`
		Secret    string    `json:"secret"`
		OTP       twoFASOTP `json:"otp"`
		UpdatedAt int64     `json:"updatedAt"`
		Order     struct {
			Position int `json:"position"`
		} `json:"order"`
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
				TokenType: strings.ToUpper(string(e.EffectiveType())),
				Counter:   exportCounter(e),
			},
		}

		services[i].Order.Position = i
		if !e.CreatedAt.IsZero() {
			services[i].UpdatedAt = e.CreatedAt.UnixMilli()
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
