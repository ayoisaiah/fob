package config

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

const stratumTOTP = 2

// BackupParseOpts configures optional behavior when parsing backups.
type BackupParseOpts struct {
	// Password is called on demand if the backup is encrypted.
	Password func() (string, error)
}

// ParseBackup accepts plaintext backups in any supported format using auto-detection.
// Never include the input or decoder errors in diagnostics.
func ParseBackup(data []byte) ([]NewOpts, int, error) {
	return ParseBackupWithFormat(data, FormatAuto)
}

// ParseBackupWithFormat parses a plaintext backup in the specified format (or auto-detects when FormatAuto).
// Never include the input or decoder errors in diagnostics.
func ParseBackupWithFormat(data []byte, format BackupFormat) ([]NewOpts, int, error) {
	return ParseBackupWithOptions(data, format, BackupParseOpts{})
}

// ParseBackupWithOptions parses a backup in the specified format (or auto-detects when FormatAuto),
// invoking opts.Password if decryption is required.
// Never include the input or decoder errors in diagnostics.
func ParseBackupWithOptions(
	data []byte,
	format BackupFormat,
	opts BackupParseOpts,
) ([]NewOpts, int, error) {
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(data) == 0 {
		return nil, 0, errors.New("no TOTP accounts found in plaintext backup")
	}

	if format == "" || format == FormatAuto {
		detected, err := detectBackupFormat(data)
		if err != nil {
			return nil, 0, err
		}

		format = detected
	}

	var (
		entries []NewOpts
		skipped int
		err     error
	)

	switch format {
	case FormatStratum:
		entries, skipped, err = parseStratumBackup(data)
	case FormatAegis:
		entries, skipped, err = parseAegisBackup(data, opts.Password)
	case Format2FAS:
		entries, skipped, err = parse2FASBackup(data)
	case FormatBitwarden:
		entries, skipped, err = parseBitwardenBackup(data)
	case FormatFob:
		return parseFobBackup(data)
	case FormatOTPAuth, FormatGoogle:
		entries, skipped, err = parseLineBackup(data, format)
	case FormatAuto:
		entries, skipped, err = parseLineBackup(data, FormatAuto)
	default:
		return nil, 0, fmt.Errorf("unsupported backup format %q", format)
	}

	if err != nil {
		return nil, 0, err
	}

	return validateBackupEntries(entries, skipped)
}

func validateBackupEntries(entries []NewOpts, skipped int) ([]NewOpts, int, error) {
	if len(entries) == 0 {
		return nil, skipped, errors.New("no TOTP accounts found in backup")
	}

	for i := range entries {
		normalizeImportedEntry(&entries[i])

		if err := ValidateLabelLength(entries[i].Issuer, entries[i].Account); err != nil {
			return nil, 0, fmt.Errorf("TOTP entry %d: %w", i+1, err)
		}

		if entries[i].Issuer == "" ||
			strings.IndexFunc(entries[i].Label(), unicode.IsControl) >= 0 {
			return nil, 0, fmt.Errorf("TOTP entry %d: invalid label", i+1)
		}
	}

	return entries, skipped, nil
}

func normalizeImportedEntry(e *NewOpts) {
	if e.Issuer == "" {
		e.Issuer, e.Account = e.Account, ""
	}

	e.Type = TypeTOTP
	e.Algorithm = cmp.Or(e.Algorithm, AlgoSHA1)
}

func detectBackupFormat(data []byte) (BackupFormat, error) {
	if !bytes.HasPrefix(data, []byte("{")) {
		return FormatAuto, nil
	}

	//nolint:tagliatelle // Third-party backup schemas use mixed casing.
	var probe struct {
		Authenticators    json.RawMessage `json:"Authenticators"`
		DB                json.RawMessage `json:"db"`
		Header            json.RawMessage `json:"header"`
		Services          json.RawMessage `json:"services"`
		ServicesEncrypted string          `json:"servicesEncrypted"`
		Encrypted         *bool           `json:"encrypted"`
		Items             json.RawMessage `json:"items"`
		Version           int             `json:"version"`
	}
	if json.Unmarshal(data, &probe) != nil {
		return "", errors.New("invalid JSON backup")
	}

	switch {
	case len(probe.Authenticators) > 0:
		return FormatStratum, nil
	case len(probe.DB) > 0 || len(probe.Header) > 0:
		return FormatAegis, nil
	case len(probe.Services) > 0 || probe.ServicesEncrypted != "":
		return Format2FAS, nil
	case probe.Encrypted != nil:
		return FormatBitwarden, nil
	case probe.Version > 0 && len(probe.Items) > 0:
		return FormatFob, nil
	case len(probe.Items) > 0:
		return FormatBitwarden, nil
	default:
		return "", errors.New("unrecognized JSON backup format")
	}
}

func parseLineBackup(data []byte, format BackupFormat) ([]NewOpts, int, error) {
	var entries []NewOpts

	batches := make(map[uint64]migrationBatch)
	skipped := 0
	lineNum := 0

	for line := range bytes.SplitSeq(data, []byte("\n")) {
		lineNum++

		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}

		if bytes.HasPrefix(line, []byte("otpauth-migration://")) {
			if format == FormatOTPAuth {
				return nil, 0, fmt.Errorf("line %d: %w", lineNum, errInvalidScheme)
			}

			batch, batchSkipped, err := parseGoogleMigrationURI(string(line), batches)
			if err != nil {
				return nil, 0, fmt.Errorf("line %d: %w", lineNum, err)
			}

			entries = append(entries, batch...)
			skipped += batchSkipped

			continue
		}

		if format == FormatGoogle {
			return nil, 0, fmt.Errorf("line %d: %w", lineNum, errInvalidMigrationURI)
		}

		o, err := parseBackupURI(string(line))
		if errors.Is(err, errUnsupportedType) {
			skipped++
			continue
		}

		if err != nil {
			return nil, 0, fmt.Errorf("line %d: %w", lineNum, err)
		}

		entries = append(entries, *o)
	}

	for _, batch := range batches {
		if uint64(len(batch.seen)) != batch.size {
			return nil, 0, fmt.Errorf(
				"incomplete Google migration batch: received %d of %d parts",
				len(batch.seen),
				batch.size,
			)
		}
	}

	return entries, skipped, nil
}

func parseStratumBackup(data []byte) ([]NewOpts, int, error) {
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

	algorithms := [...]Algorithm{AlgoSHA1, AlgoSHA256, AlgoSHA512}

	var entries []NewOpts

	skipped := 0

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

	return entries, skipped, nil
}

func parseAegisBackup(data []byte, passwordFn func() (string, error)) ([]NewOpts, int, error) {
	type aegisDB struct {
		Version int `json:"version"`
		Entries []struct {
			Type     string `json:"type"`
			Name     string `json:"name"`
			Issuer   string `json:"issuer"`
			Favorite bool   `json:"favorite"`
			Info     struct {
				Secret string `json:"secret"`
				Algo   string `json:"algo"`
				Digits *int   `json:"digits"`
				Period *int   `json:"period"`
			} `json:"info"`
		} `json:"entries"`
	}

	var backup struct {
		Version int `json:"version"`
		Header  *struct {
			Slots  json.RawMessage `json:"slots"`
			Params *aegisGCMParams `json:"params"`
		} `json:"header"`
		DB json.RawMessage `json:"db"`
	}
	if json.Unmarshal(data, &backup) != nil {
		return nil, 0, errors.New("invalid Aegis JSON backup")
	}

	dbBytes := bytes.TrimSpace(backup.DB)
	encrypted := false

	var (
		slots        []aegisSlot
		headerParams *aegisGCMParams
	)

	if backup.Header != nil {
		headerParams = backup.Header.Params

		rawSlots := bytes.TrimSpace(backup.Header.Slots)
		if len(rawSlots) > 0 && !bytes.Equal(rawSlots, []byte("null")) {
			if json.Unmarshal(rawSlots, &slots) != nil {
				return nil, 0, errors.New("invalid Aegis JSON backup")
			}

			encrypted = len(slots) > 0
		}
	}

	if !encrypted && bytes.HasPrefix(dbBytes, []byte(`"`)) {
		encrypted = true
	}

	if encrypted {
		decrypted, err := decryptAegisBackup(slots, headerParams, dbBytes, passwordFn)
		if err != nil {
			return nil, 0, err
		}

		dbBytes = decrypted
	}

	var db aegisDB
	if len(dbBytes) == 0 || json.Unmarshal(dbBytes, &db) != nil || db.Entries == nil {
		return nil, 0, errors.New("invalid Aegis JSON backup")
	}

	var entries []NewOpts

	skipped := 0

	for i, e := range db.Entries {
		if !strings.EqualFold(e.Type, "totp") {
			skipped++
			continue
		}

		var algo Algorithm

		if e.Info.Algo != "" {
			var err error

			algo, err = parseAlgorithm(e.Info.Algo)
			if err != nil {
				return nil, 0, fmt.Errorf("entry %d: %w", i+1, err)
			}
		}

		entries = append(entries, NewOpts{
			Issuer:    strings.TrimSpace(e.Issuer),
			Account:   strings.TrimSpace(e.Name),
			Secret:    e.Info.Secret,
			Type:      TypeTOTP,
			Algorithm: algo,
			Digits:    optionalParam(e.Info.Digits, defaultDigits),
			Period:    optionalParam(e.Info.Period, defaultPeriod),
			Pinned:    e.Favorite,
		})
	}

	return entries, skipped, nil
}

func parse2FASBackup(data []byte) ([]NewOpts, int, error) {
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

	var entries []NewOpts

	skipped := 0

	for i, s := range backup.Services {
		if s.OTP.TokenType != "" && !strings.EqualFold(s.OTP.TokenType, "TOTP") {
			skipped++
			continue
		}

		var algo Algorithm

		if s.OTP.Algorithm != "" {
			var err error

			algo, err = parseAlgorithm(s.OTP.Algorithm)
			if err != nil {
				return nil, 0, fmt.Errorf("entry %d: %w", i+1, err)
			}
		}

		entries = append(entries, NewOpts{
			Issuer:    cmp.Or(strings.TrimSpace(s.OTP.Issuer), strings.TrimSpace(s.Name)),
			Account:   strings.TrimSpace(s.OTP.Account),
			Secret:    s.Secret,
			Type:      TypeTOTP,
			Algorithm: algo,
			Digits:    optionalParam(s.OTP.Digits, defaultDigits),
			Period:    optionalParam(s.OTP.Period, defaultPeriod),
		})
	}

	return entries, skipped, nil
}

func parseBitwardenBackup(data []byte) ([]NewOpts, int, error) {
	var backup struct {
		Encrypted bool `json:"encrypted"`
		Items     []struct {
			Type  int    `json:"type"`
			Name  string `json:"name"`
			Login *struct {
				Username string `json:"username"`
				TOTP     string `json:"totp"`
			} `json:"login"`
		} `json:"items"`
	}
	if json.Unmarshal(data, &backup) != nil {
		return nil, 0, errors.New("invalid Bitwarden JSON backup")
	}

	if backup.Encrypted {
		return nil, 0, errors.New("encrypted Bitwarden backups are not supported")
	}

	if backup.Items == nil {
		return nil, 0, errors.New("invalid Bitwarden JSON backup")
	}

	const bitwardenLoginType = 1

	var entries []NewOpts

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
			if errors.Is(err, errUnsupportedType) {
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

		entries = append(entries, NewOpts{
			Issuer:    strings.TrimSpace(item.Name),
			Account:   strings.TrimSpace(item.Login.Username),
			Secret:    totp,
			Type:      TypeTOTP,
			Digits:    defaultDigits,
			Period:    defaultPeriod,
			Algorithm: AlgoSHA1,
		})
	}

	return entries, skipped, nil
}

func parseFobBackup(data []byte) ([]NewOpts, int, error) {
	var envelope struct {
		Encrypted bool `json:"encrypted"`
	}
	if json.Unmarshal(data, &envelope) != nil {
		return nil, 0, errors.New("invalid fob JSON backup")
	}

	if envelope.Encrypted {
		return nil, 0, errors.New("unsupported encrypted fob JSON backup")
	}

	var backup struct {
		Version int `json:"version"`
		Items   []struct {
			Issuer    string    `json:"issuer"`
			Account   string    `json:"account"`
			Secret    string    `json:"secret"`
			Algorithm string    `json:"algorithm"`
			Type      string    `json:"type"`
			Digits    *int      `json:"digits"`
			Period    *int      `json:"period"`
			Pinned    bool      `json:"pinned"`
			CreatedAt time.Time `json:"created_at"`
		} `json:"items"`
	}
	if json.Unmarshal(data, &backup) != nil || backup.Version != 1 || backup.Items == nil {
		return nil, 0, errors.New("invalid fob JSON backup")
	}

	entries := make([]NewOpts, len(backup.Items))
	for i := range backup.Items {
		item := &backup.Items[i]
		entries[i] = NewOpts{
			Issuer:    item.Issuer,
			Account:   item.Account,
			Secret:    item.Secret,
			Type:      OTPType(item.Type),
			Algorithm: Algorithm(item.Algorithm),
			Digits:    optionalParam(item.Digits, defaultDigits),
			Period:    optionalParam(item.Period, defaultPeriod),
			Pinned:    item.Pinned,
			CreatedAt: item.CreatedAt,
		}
	}

	return ParseFobEntries(entries)
}

// ParseFobEntries filters and normalizes decoded JSON or binary fob entries in place.
func ParseFobEntries(items []NewOpts) ([]NewOpts, int, error) {
	entries := items[:0]
	for i := range items {
		item := &items[i]
		if item.Type != "" && !strings.EqualFold(string(item.Type), string(TypeTOTP)) {
			continue
		}

		algo, err := parseAlgorithm(string(item.Algorithm))
		if err != nil {
			return nil, 0, fmt.Errorf("entry %d: %w", i+1, err)
		}

		item.Algorithm = algo
		item.Issuer = strings.TrimSpace(item.Issuer)
		item.Account = strings.TrimSpace(item.Account)
		entries = append(entries, *item)
	}

	return validateBackupEntries(entries, len(items)-len(entries))
}

func parseBackupURI(uri string) (*NewOpts, error) {
	entry, err := parseOTPUri(uri)
	if err != nil {
		return nil, err
	}

	entry.Digits = cmp.Or(entry.Digits, defaultDigits)
	entry.Period = cmp.Or(entry.Period, defaultPeriod)

	return entry, nil
}

func optionalParam(value *int, fallback int) int {
	if value == nil {
		return fallback
	}

	return *value
}
