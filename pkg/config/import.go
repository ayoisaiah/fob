package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// ParseBackup accepts plaintext Stratum JSON or one otpauth URI per line.
// Never include the input or decoder errors in diagnostics.
func ParseBackup(data []byte) ([]NewOpts, int, error) {
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))

	var entries []NewOpts

	skipped := 0

	if bytes.HasPrefix(data, []byte("{")) {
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

		const stratumTOTP = 2

		algorithms := [...]Algorithm{AlgoSHA1, AlgoSHA256, AlgoSHA512}

		for i, a := range backup.Authenticators {
			if a.Type != stratumTOTP {
				skipped++
				continue
			}

			if a.Algorithm < 0 || a.Algorithm >= len(algorithms) {
				return nil, 0, fmt.Errorf("entry %d: unsupported algorithm", i+1)
			}

			entries = append(entries, NewOpts{
				Issuer:    strings.TrimSpace(a.Issuer),
				Account:   strings.TrimSpace(a.Username),
				Secret:    a.Secret,
				Type:      TypeTOTP,
				Algorithm: algorithms[a.Algorithm],
				Digits:    a.Digits,
				Period:    a.Period,
			})
		}
	} else {
		for i, line := range bytes.Split(data, []byte("\n")) {
			line = bytes.TrimSpace(line)
			if len(line) == 0 {
				continue
			}

			o, err := parseOTPUri(string(line))
			if errors.Is(err, errUnsupportedType) {
				skipped++
				continue
			}

			if err != nil {
				return nil, 0, fmt.Errorf("line %d: %w", i+1, err)
			}

			if o.Issuer == "" {
				o.Issuer, o.Account = o.Account, ""
			}

			if o.Digits == 0 {
				o.Digits = defaultDigits
			}

			if o.Period == 0 {
				o.Period = defaultPeriod
			}

			if o.Algorithm == "" {
				o.Algorithm = AlgoSHA1
			}

			entries = append(entries, *o)
		}
	}

	if len(entries) == 0 {
		return nil, skipped, errors.New("no TOTP accounts found in plaintext backup")
	}

	for i, e := range entries {
		if e.Issuer == "" || strings.IndexFunc(e.Label(), unicode.IsControl) >= 0 {
			return nil, 0, fmt.Errorf("TOTP entry %d: invalid label", i+1)
		}
	}

	return entries, skipped, nil
}
