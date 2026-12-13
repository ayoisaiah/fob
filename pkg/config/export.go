package config

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// FormatBackup serializes entries into the requested plaintext backup format.
func FormatBackup(entries []NewOpts, format BackupFormat) ([]byte, error) {
	switch format {
	case FormatOTPAuth:
		return formatOTPAuthBackup(entries), nil
	case FormatStratum:
		return formatStratumBackup(entries)
	case FormatAegis:
		return formatAegisBackup(entries)
	case Format2FAS:
		return format2FASBackup(entries)
	case FormatGoogle:
		return encodeGoogleMigration(entries)
	case FormatBitwarden:
		return formatBitwardenBackup(entries)
	case FormatFob:
		return formatFobBackup(entries)
	case FormatAuto:
		return nil, fmt.Errorf("unsupported export format %q", format)
	default:
		return nil, fmt.Errorf("unsupported export format %q", format)
	}
}

// FormatOTPUri builds a standard otpauth://totp/ URI for a single entry.
func FormatOTPUri(entry *NewOpts) string {
	label := entry.Issuer + ":" + entry.Account
	algo := cmp.Or(entry.Algorithm, AlgoSHA1)
	digits := cmp.Or(entry.Digits, defaultDigits)
	period := cmp.Or(entry.Period, defaultPeriod)

	q := url.Values{}
	q.Set("secret", entry.Secret)
	q.Set("issuer", entry.Issuer)
	q.Set("algorithm", string(algo))
	q.Set("digits", strconv.Itoa(digits))
	q.Set("period", strconv.Itoa(period))

	u := url.URL{
		Scheme:   string(FormatOTPAuth),
		Host:     string(TypeTOTP),
		Path:     "/" + label,
		RawQuery: q.Encode(),
	}

	return u.String()
}

func formatOTPAuthBackup(entries []NewOpts) []byte {
	if len(entries) == 0 {
		return nil
	}

	lines := make([]string, len(entries))
	for i := range entries {
		lines[i] = FormatOTPUri(&entries[i])
	}

	return []byte(strings.Join(lines, "\n") + "\n")
}

func formatStratumBackup(entries []NewOpts) ([]byte, error) {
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
		case AlgoSHA1, "":
			algoIdx = 0
		case AlgoSHA256:
			algoIdx = 1
		case AlgoSHA512:
			algoIdx = 2
		}

		out.Authenticators[i] = stratumAuth{
			Type:      stratumTOTP,
			Issuer:    e.Issuer,
			Username:  e.Account,
			Secret:    e.Secret,
			Algorithm: algoIdx,
			Digits:    cmp.Or(e.Digits, defaultDigits),
			Period:    cmp.Or(e.Period, defaultPeriod),
		}
	}

	return marshalIndentedJSON(out)
}

func formatAegisBackup(entries []NewOpts) ([]byte, error) {
	type aegisInfo struct {
		Secret string `json:"secret"`
		Algo   string `json:"algo"`
		Digits int    `json:"digits"`
		Period int    `json:"period"`
	}

	type aegisEntry struct {
		Type     string    `json:"type"`
		UUID     string    `json:"uuid"`
		Name     string    `json:"name"`
		Issuer   string    `json:"issuer"`
		Favorite bool      `json:"favorite"`
		Info     aegisInfo `json:"info"`
	}

	aegisEntries := make([]aegisEntry, len(entries))
	for i := range entries {
		e := &entries[i]
		aegisEntries[i] = aegisEntry{
			Type:     string(TypeTOTP),
			UUID:     newUUIDv4(),
			Name:     e.Account,
			Issuer:   e.Issuer,
			Favorite: e.Pinned,
			Info: aegisInfo{
				Secret: e.Secret,
				Algo:   string(cmp.Or(e.Algorithm, AlgoSHA1)),
				Digits: cmp.Or(e.Digits, defaultDigits),
				Period: cmp.Or(e.Period, defaultPeriod),
			},
		}
	}

	out := struct {
		Version int `json:"version"`
		Header  struct {
			Slots  any `json:"slots"`
			Params any `json:"params"`
		} `json:"header"`
		DB struct {
			Version int          `json:"version"`
			Entries []aegisEntry `json:"entries"`
		} `json:"db"`
	}{
		Version: 1,
	}
	out.DB.Version = 2
	out.DB.Entries = aegisEntries

	return marshalIndentedJSON(out)
}

func format2FASBackup(entries []NewOpts) ([]byte, error) {
	//nolint:tagliatelle // 2FAS uses camelCase keys.
	type twoFASOTP struct {
		Label     string `json:"label"`
		Account   string `json:"account,omitempty"`
		Issuer    string `json:"issuer"`
		Digits    int    `json:"digits"`
		Period    int    `json:"period"`
		Algorithm string `json:"algorithm"`
		TokenType string `json:"tokenType"`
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
				Digits:    cmp.Or(e.Digits, defaultDigits),
				Period:    cmp.Or(e.Period, defaultPeriod),
				Algorithm: string(cmp.Or(e.Algorithm, AlgoSHA1)),
				TokenType: "TOTP",
			},
		}
	}

	const twoFASSchemaVersion = 4

	//nolint:tagliatelle // 2FAS uses camelCase keys.
	out := struct {
		Services      []twoFASService `json:"services"`
		SchemaVersion int             `json:"schemaVersion"`
		AppOrigin     string          `json:"appOrigin"`
	}{
		Services:      services,
		SchemaVersion: twoFASSchemaVersion,
		AppOrigin:     AppName,
	}

	return marshalIndentedJSON(out)
}

func formatBitwardenBackup(entries []NewOpts) ([]byte, error) {
	type bwLogin struct {
		Username string `json:"username,omitempty"`
		TOTP     string `json:"totp"`
	}

	type bwItem struct {
		ID    string  `json:"id"`
		Type  int     `json:"type"`
		Name  string  `json:"name"`
		Login bwLogin `json:"login"`
	}

	items := make([]bwItem, len(entries))
	for i := range entries {
		e := &entries[i]
		items[i] = bwItem{
			ID:   newUUIDv4(),
			Type: 1,
			Name: e.Issuer,
			Login: bwLogin{
				Username: e.Account,
				TOTP:     FormatOTPUri(e),
			},
		}
	}

	out := struct {
		Encrypted bool     `json:"encrypted"`
		Items     []bwItem `json:"items"`
	}{
		Encrypted: false,
		Items:     items,
	}

	return marshalIndentedJSON(out)
}

func formatFobBackup(entries []NewOpts) ([]byte, error) {
	type fobItem struct {
		Issuer    string    `json:"issuer"`
		Account   string    `json:"account,omitempty"`
		Secret    string    `json:"secret"`
		Algorithm Algorithm `json:"algorithm"`
		Type      OTPType   `json:"type"`
		Digits    int       `json:"digits"`
		Period    int       `json:"period"`
		Pinned    bool      `json:"pinned,omitempty"`
		CreatedAt time.Time `json:"created_at,omitzero"`
	}

	items := make([]fobItem, len(entries))
	for i := range entries {
		e := &entries[i]
		items[i] = fobItem{
			Issuer:    e.Issuer,
			Account:   e.Account,
			Secret:    e.Secret,
			Algorithm: cmp.Or(e.Algorithm, AlgoSHA1),
			Type:      TypeTOTP,
			Digits:    cmp.Or(e.Digits, defaultDigits),
			Period:    cmp.Or(e.Period, defaultPeriod),
			Pinned:    e.Pinned,
			CreatedAt: e.CreatedAt,
		}
	}

	out := struct {
		Version    int       `json:"version"`
		ExportedAt time.Time `json:"exported_at"`
		Items      []fobItem `json:"items"`
	}{
		Version:    1,
		ExportedAt: time.Now().UTC(),
		Items:      items,
	}

	return marshalIndentedJSON(out)
}

func marshalIndentedJSON(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}

	return append(data, '\n'), nil
}

func newUUIDv4() string {
	var b [16]byte

	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80

	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
