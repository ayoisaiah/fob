package backup

import (
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"
)

// Stratum uses numeric OTP type IDs starting at one (index 3 is unused mOTP).
var stratumTypes = []account.Type{
	"",
	account.TypeHOTP,
	account.TypeTOTP,
	"",
	account.TypeSteam,
	account.TypeYandex,
}

var stratumFormat = Format{
	Name:       FormatStratum,
	Aliases:    []string{"authenticator-pro"},
	Types:      allOTPTypes,
	MaxCounter: math.MaxInt64,
	checkExport: func(e *account.Entry) error {
		const minPIN, maxPIN = 4, 16

		if e.EffectiveType() == account.TypeSteam {
			return checkDefaultSettings(e)
		}

		if e.EffectiveType() == account.TypeYandex && (len(e.PIN) < minPIN || len(e.PIN) > maxPIN) {
			return errors.New("invalid Yandex PIN length")
		}

		return checkYandexExport(e)
	},
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, []SkippedEntry, error) {
		return parseStratumBackup(data)
	},
	Write: formatStratumBackup,
}

func parseStratumBackup(data []byte) ([]account.Entry, []SkippedEntry, error) {
	var backup struct {
		Authenticators []struct {
			Counter   *uint64
			Digits    *int
			Period    *int
			Issuer    string
			Username  string
			Secret    string
			Pin       string
			Type      int
			Algorithm int
		}
	}
	if unmarshalBackupJSON(data, &backup) != nil || backup.Authenticators == nil {
		return nil, nil, errors.New("invalid Authenticator Pro JSON backup")
	}

	algorithms := [...]account.Algorithm{account.AlgoSHA1, account.AlgoSHA256, account.AlgoSHA512}

	var (
		entries []account.Entry
		skipped []SkippedEntry
	)

	for i, a := range backup.Authenticators {
		name := entryName(a.Issuer, a.Username, i+1)

		if a.Type <= 0 || a.Type >= len(stratumTypes) || stratumTypes[a.Type] == "" {
			skipped = append(skipped, SkippedEntry{Name: name, Reason: "unsupported OTP type"})
			continue
		}

		if stratumTypes[a.Type] == account.TypeHOTP && a.Counter == nil {
			skipped = append(
				skipped,
				SkippedEntry{Name: name, Reason: "missing counter for HOTP account"},
			)
			continue
		}

		if a.Algorithm < 0 || a.Algorithm >= len(algorithms) {
			skipped = append(
				skipped,
				SkippedEntry{Name: name, Reason: "unsupported hashing algorithm"},
			)
			continue
		}

		entry := account.Entry{
			Type:      stratumTypes[a.Type],
			PIN:       a.Pin,
			Issuer:    strings.TrimSpace(a.Issuer),
			Account:   strings.TrimSpace(a.Username),
			Secret:    a.Secret,
			Algorithm: algorithms[a.Algorithm],
		}
		if entry.Type == account.TypeSteam || entry.Type == account.TypeYandex {
			// Stratum ignores the saved digits and period for fixed schemes.
			a.Digits, a.Period = nil, nil
		}

		applyBackupSettings(&entry, a.Digits, a.Period, a.Counter)
		entries = append(entries, entry)
	}

	return entries, skipped, nil
}

func formatStratumBackup(entries []account.Entry) ([]byte, error) {
	//nolint:tagliatelle // Stratum / Authenticator Pro uses PascalCase keys.
	type stratumAuth struct {
		Pin       string `json:"Pin,omitempty"`
		Issuer    string `json:"Issuer"`
		Username  string `json:"Username,omitempty"`
		Secret    string `json:"Secret"`
		Counter   uint64 `json:"Counter"`
		Type      int    `json:"Type"`
		Algorithm int    `json:"Algorithm"`
		Digits    int    `json:"Digits"`
		Period    int    `json:"Period"`
	}

	//nolint:tagliatelle // Stratum / Authenticator Pro uses PascalCase keys.
	out := struct {
		Authenticators []stratumAuth `json:"Authenticators"`
	}{
		Authenticators: make([]stratumAuth, len(entries)),
	}

	for i := range entries {
		e := &entries[i]

		algoIdx := 0

		switch e.Algorithm {
		case account.AlgoSHA1, "":
			algoIdx = 0
		case account.AlgoSHA256:
			algoIdx = 1
		case account.AlgoSHA512:
			algoIdx = 2
		}

		out.Authenticators[i] = stratumAuth{
			Type:      slices.Index(stratumTypes, e.EffectiveType()),
			Pin:       e.PIN,
			Counter:   e.Counter,
			Issuer:    e.Issuer,
			Username:  e.Account,
			Secret:    e.Secret,
			Algorithm: algoIdx,
			Digits:    e.Digits,
			Period:    e.Period,
		}
	}

	return marshalIndentedJSON(out)
}
