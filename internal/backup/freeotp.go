package backup

import (
	"cmp"
	"encoding/base32"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"
)

var freeOTPBase32 = base32.StdEncoding.WithPadding(base32.NoPadding)

var freeOTPFormat = Format{
	Name:       FormatFreeOTP,
	Aliases:    []string{"freeotp+", "freeotp-plus"},
	Types:      totpHOTPTypes,
	MaxCounter: math.MaxInt64,
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, []SkippedEntry, error) {
		return parseFreeOTPBackup(data)
	},
	Write: formatFreeOTPBackup,
}

func parseFreeOTPBackup(data []byte) ([]account.Entry, []SkippedEntry, error) {
	//nolint:tagliatelle // FreeOTP+ uses camelCase JSON keys.
	var backup struct {
		Tokens []struct {
			Counter   *uint64 `json:"counter"`
			Digits    *int    `json:"digits"`
			Period    *int    `json:"period"`
			Type      string  `json:"type"`
			Algo      string  `json:"algo"`
			IssuerExt string  `json:"issuerExt"`
			IssuerInt string  `json:"issuerInt"`
			Label     string  `json:"label"`
			Secret    []int8  `json:"secret"`
		} `json:"tokens"`
	}
	if unmarshalBackupJSON(data, &backup) != nil {
		return nil, nil, errors.New("invalid FreeOTP+ JSON backup")
	}

	if backup.Tokens == nil {
		return nil, nil, errors.New("invalid FreeOTP+ JSON backup")
	}

	var (
		entries []account.Entry
		skipped []SkippedEntry
	)

	for i := range backup.Tokens {
		tok := &backup.Tokens[i]
		issuer := cmp.Or(strings.TrimSpace(tok.IssuerExt), strings.TrimSpace(tok.IssuerInt))
		accountName := strings.TrimSpace(tok.Label)
		name := entryName(issuer, accountName, i+1)

		typ, reason := parseBackupType(totpHOTPTypes, tok.Type, tok.Counter)
		if reason != "" {
			skipped = append(skipped, SkippedEntry{Name: name, Reason: reason})
			continue
		}

		var algo account.Algorithm

		if tok.Algo != "" {
			var err error

			algo, err = account.ParseAlgorithm(tok.Algo)
			if err != nil {
				skipped = append(skipped, SkippedEntry{Name: name, Reason: err.Error()})
				continue
			}
		}

		rawSecret := make([]byte, len(tok.Secret))
		for j, b := range tok.Secret {
			//nolint:gosec // FreeOTP+ stores raw secret bytes as signed int8.
			rawSecret[j] = byte(b)
		}

		secret := freeOTPBase32.EncodeToString(rawSecret)
		clear(rawSecret)

		entry := account.Entry{
			Type:      typ,
			Issuer:    issuer,
			Account:   accountName,
			Secret:    secret,
			Algorithm: algo,
		}
		applyBackupSettings(&entry, tok.Digits, tok.Period, tok.Counter)
		entries = append(entries, entry)
	}

	return entries, skipped, nil
}

func formatFreeOTPBackup(entries []account.Entry) ([]byte, error) {
	//nolint:tagliatelle // FreeOTP+ uses camelCase JSON keys.
	type freeOTPToken struct {
		Type      string `json:"type"`
		Algo      string `json:"algo"`
		IssuerExt string `json:"issuerExt"`
		IssuerInt string `json:"issuerInt"`
		Label     string `json:"label"`
		Secret    []int8 `json:"secret"`
		Digits    int    `json:"digits"`
		Period    int    `json:"period"`
		Counter   uint64 `json:"counter"`
	}

	tokens := make([]freeOTPToken, len(entries))
	order := make([]string, len(entries))

	for i := range entries {
		e := &entries[i]

		decoded, err := freeOTPBase32.DecodeString(strings.ToUpper(e.Secret))
		if err != nil {
			return nil, fmt.Errorf("entry %d: encode FreeOTP+ secret: %w", i+1, err)
		}

		signed := make([]int8, len(decoded))
		for j, b := range decoded {
			signed[j] = int8(b) //nolint:gosec // FreeOTP+ stores raw secret bytes as signed int8.
		}

		clear(decoded)

		tokens[i] = freeOTPToken{
			Type:      strings.ToUpper(string(e.EffectiveType())),
			Counter:   e.Counter,
			Algo:      string(e.Algorithm),
			IssuerExt: e.Issuer,
			IssuerInt: e.Issuer,
			Label:     e.Account,
			Secret:    signed,
			Digits:    e.Digits,
			Period:    cmp.Or(e.Period, account.DefaultPeriod),
		}
		order[i] = e.Label()
	}

	//nolint:tagliatelle // FreeOTP+ uses camelCase JSON keys.
	out := struct {
		Tokens     []freeOTPToken `json:"tokens"`
		TokenOrder []string       `json:"tokenOrder"`
	}{
		Tokens:     tokens,
		TokenOrder: order,
	}

	return marshalIndentedJSON(out)
}
