package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"
)

const stratumTOTP = 2

var stratumFormat = Format{
	Name:    FormatStratum,
	Aliases: []string{"authenticator-pro", "authenticatorpro"},
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, int, error) {
		return parseStratumBackup(data)
	},
	Write: formatStratumBackup,
}

func parseStratumBackup(data []byte) ([]account.Entry, int, error) {
	var backup struct {
		Authenticators []struct {
			Issuer    string
			Username  string
			Secret    string
			Type      int
			Algorithm int
			Digits    int
			Period    int
		}
	}
	if json.Unmarshal(data, &backup) != nil || backup.Authenticators == nil {
		return nil, 0, errors.New("invalid Authenticator Pro JSON backup")
	}

	algorithms := [...]account.Algorithm{account.AlgoSHA1, account.AlgoSHA256, account.AlgoSHA512}

	var entries []account.Entry

	skipped := 0

	for i, a := range backup.Authenticators {
		if a.Type != stratumTOTP {
			skipped++
			continue
		}

		if a.Algorithm < 0 || a.Algorithm >= len(algorithms) {
			return nil, 0, fmt.Errorf("entry %d: unsupported algorithm", i+1)
		}

		entries = append(entries, account.Entry{
			Issuer:    strings.TrimSpace(a.Issuer),
			Account:   strings.TrimSpace(a.Username),
			Secret:    a.Secret,
			Algorithm: algorithms[a.Algorithm],
			Digits:    a.Digits,
			Period:    a.Period,
		})
	}

	return entries, skipped, nil
}

func formatStratumBackup(entries []account.Entry) ([]byte, error) {
	//nolint:tagliatelle // Stratum / Authenticator Pro uses PascalCase keys.
	type stratumAuth struct {
		Issuer    string `json:"Issuer"`
		Username  string `json:"Username,omitempty"`
		Secret    string `json:"Secret"`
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
			Type:      stratumTOTP,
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
