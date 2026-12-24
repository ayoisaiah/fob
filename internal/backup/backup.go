package backup

import (
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/otpauth"
	"github.com/ayoisaiah/fob/internal/vaultfile"
)

// PasswordFunc is called on demand when parsing an encrypted backup.
type PasswordFunc func() (string, error)

// SkippedEntry describes an entry left out during backup import.
type SkippedEntry struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Format describes a backup serialization format in the registry.
type Format struct {
	Parse       func(data []byte, password PasswordFunc) ([]account.Entry, []SkippedEntry, error)
	Write       func(entries []account.Entry) ([]byte, error)
	Encrypt     func(entries []account.Entry, password string) ([]byte, error)
	checkExport func(*account.Entry) error
	Name        string
	Aliases     []string
	Types       []account.Type
	MaxCounter  uint64
}

const unsupportedOTPType = "unsupported OTP type"

const (
	totpType        = "TOTP"
	FormatAuto      = "auto"
	FormatOTPAuth   = "otpauth"
	FormatStratum   = "stratum"
	FormatAegis     = "aegis"
	Format2FAS      = "2fas"
	FormatGoogle    = "google"
	FormatBitwarden = "bitwarden"
	FormatEnte      = "ente"
	FormatFreeOTP   = "freeotp"
	FormatAndOTP    = "andotp"
	FormatKeePassXC = "keepassxc"
	FormatFob       = "fob"
)

var formats = []Format{
	otpauthFormat,
	stratumFormat,
	aegisFormat,
	twoFASFormat,
	googleFormat,
	bitwardenFormat,
	enteFormat,
	freeOTPFormat,
	andOTPFormat,
	keePassXCFormat,
	fobFormat,
}

// Formats returns the registered formats in canonical display order.
func Formats() []Format {
	return slices.Clone(formats)
}

// SupportsEncryption reports whether the named format supports encrypted export.
func (f *Format) SupportsEncryption() bool {
	return f.Encrypt != nil
}

// Lookup resolves a user-supplied format name or alias.
// When allowAuto is true, empty string or "auto" returns Format{Name: FormatAuto}.
func Lookup(raw string, allowAuto bool) (Format, error) {
	norm := strings.ToLower(strings.TrimSpace(raw))
	if norm == "" || norm == FormatAuto {
		if allowAuto {
			return Format{Name: FormatAuto}, nil
		}

		return Format{}, fmt.Errorf("backup format is required (one of: %s)", FormatList(false))
	}

	for _, f := range formats {
		if f.Name == norm || slices.Contains(f.Aliases, norm) {
			return f, nil
		}
	}

	return Format{}, fmt.Errorf(
		"unsupported backup format %q (supported: %s)",
		raw,
		FormatList(false),
	)
}

// FormatList returns the registered format names in canonical display order.
// When includeAuto is true, "auto" is prepended for import usage.
func FormatList(includeAuto bool) string {
	names := make([]string, 0, len(formats)+1)
	if includeAuto {
		names = append(names, FormatAuto)
	}

	for _, f := range formats {
		names = append(names, f.Name)
	}

	return strings.Join(names, ", ")
}

// Parse parses a backup in the specified format name (or auto-detects when empty or "auto"),
// invoking password if decryption is required.
// Returned errors intentionally omit the input and decoder errors.
func Parse(
	data []byte,
	formatName string,
	password PasswordFunc,
) ([]account.Entry, []SkippedEntry, error) {
	if !isEncryptedAndOTP(data) && !vaultfile.IsEncrypted(data) {
		data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	}

	if len(data) == 0 {
		return nil, nil, errors.New("no OTP accounts found in plaintext backup")
	}

	if formatName == "" || formatName == FormatAuto {
		detected, err := detectFormat(data)
		if err != nil {
			return nil, nil, err
		}

		if detected == FormatAuto {
			entries, skipped, err := parseLineBackup(data, FormatAuto)
			if err != nil {
				return nil, nil, err
			}

			return validateEntries(entries, skipped)
		}

		formatName = detected
	}

	f, err := Lookup(formatName, false)
	if err != nil {
		return nil, nil, err
	}

	entries, skipped, err := f.Parse(data, password)
	if err != nil {
		return nil, nil, err
	}

	return validateEntries(entries, skipped)
}

var (
	allOTPTypes = []account.Type{
		account.TypeTOTP,
		account.TypeHOTP,
		account.TypeSteam,
		account.TypeYandex,
	}
	totpHOTPSteamTypes = []account.Type{
		account.TypeTOTP,
		account.TypeHOTP,
		account.TypeSteam,
	}
	totpHOTPTypes = []account.Type{
		account.TypeTOTP,
		account.TypeHOTP,
	}
)

// SupportsType reports whether the format can represent typ.
func (f *Format) SupportsType(typ account.Type) bool {
	return slices.Contains(f.Types, typ)
}

func (f *Format) checkTypes(entries []account.Entry) error {
	for i := range entries {
		e := &entries[i]
		if err := f.checkEntry(e); err != nil {
			label := e.Label()
			if label == "" {
				return fmt.Errorf(
					"%s export entry %d (%s): %w",
					f.Name,
					i+1,
					e.EffectiveType(),
					err,
				)
			}

			return fmt.Errorf(
				"%s export %q (%s): %w (pass queries to 'fob export' to select specific accounts)",
				f.Name,
				label,
				e.EffectiveType(),
				err,
			)
		}
	}

	return nil
}

func (f *Format) checkEntry(e *account.Entry) error {
	typ := e.EffectiveType()
	if !f.SupportsType(typ) {
		return errors.New(unsupportedOTPType)
	}

	if typ == account.TypeHOTP && f.MaxCounter > 0 && e.Counter > f.MaxCounter {
		return errors.New("counter out of range")
	}

	if f.checkExport != nil {
		return f.checkExport(e)
	}

	return nil
}

// Aegis and Stratum store a 16-byte Yandex key with fixed OTP settings.
func checkYandexExport(e *account.Entry) error {
	if e.EffectiveType() != account.TypeYandex {
		return nil
	}

	key, err := otp.DecodeSecret(e.Secret)
	clear(key)

	if err != nil || len(key) != otp.YandexKeySize {
		return errors.New("invalid Yandex key length")
	}

	return checkDefaultSettings(e)
}

func checkDefaultSettings(e *account.Entry) error {
	scheme := account.SchemeFor(e.EffectiveType())
	if e.Period != scheme.DefaultPeriod || e.Digits != scheme.DefaultDigits {
		return errors.New("cannot preserve custom OTP settings")
	}

	return nil
}

func stripControl(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}

		return r
	}, s)
}

func entryName(issuer, accountName string, index int) string {
	issuer = strings.TrimSpace(stripControl(issuer))
	accountName = strings.TrimSpace(stripControl(accountName))

	switch {
	case issuer != "" && accountName != "":
		return issuer + ":" + accountName
	case issuer != "":
		return issuer
	case accountName != "":
		return accountName
	default:
		return fmt.Sprintf("entry %d", index)
	}
}

// Imported HOTP entries need an explicit counter. Never reset a missing counter to zero.
func parseBackupType(
	types []account.Type,
	raw string,
	counter *uint64,
) (typ account.Type, reason string) {
	typ, err := account.ParseType(raw)
	if err != nil || !slices.Contains(types, typ) {
		return "", unsupportedOTPType
	}

	if typ == account.TypeHOTP && counter == nil {
		return "", otpauth.ErrMissingCounter.Error()
	}

	return typ, ""
}

func applyBackupSettings(e *account.Entry, digits, period *int, counter *uint64) {
	e.ApplyDefaults()

	e.Digits = optionalParam(digits, e.Digits)
	if e.IsTimeBased() {
		e.Period = optionalParam(period, e.Period)
	} else if counter != nil {
		e.Counter = *counter
	}
}

func exportCounter(e *account.Entry) *uint64 {
	if e.IsTimeBased() {
		return nil
	}

	return &e.Counter
}

// Write serializes entries into the requested plaintext backup format.
func Write(entries []account.Entry, formatName string) ([]byte, error) {
	f, err := Lookup(formatName, false)
	if err != nil {
		return nil, fmt.Errorf("unsupported export format %q", formatName)
	}

	if err := f.checkTypes(entries); err != nil {
		return nil, err
	}

	return f.Write(entries)
}

// Encrypt serializes entries into an encrypted backup for formats that support it.
func Encrypt(entries []account.Entry, formatName, password string) ([]byte, error) {
	f, err := Lookup(formatName, false)
	if err != nil || f.Encrypt == nil {
		return nil, fmt.Errorf("encryption is not supported for %s format", formatName)
	}

	if err := f.checkTypes(entries); err != nil {
		return nil, err
	}

	return f.Encrypt(entries, password)
}

func validateEntries(
	entries []account.Entry,
	skipped []SkippedEntry,
) ([]account.Entry, []SkippedEntry, error) {
	valid := make([]account.Entry, 0, len(entries))

	for i := range entries {
		e := entries[i]
		if e.Issuer == "" {
			e.Issuer, e.Account = e.Account, ""
		}

		name := entryName(e.Issuer, e.Account, i+1)

		// Explicit 0 in a backup file must be rejected rather than defaulted.
		if e.Digits == 0 ||
			(e.EffectiveType() != account.TypeHOTP && e.Period == 0) {
			skipped = append(skipped, SkippedEntry{
				Name:   name,
				Reason: "invalid digits or period",
			})

			continue
		}

		if err := e.Normalize(); err != nil {
			skipped = append(skipped, SkippedEntry{
				Name:   name,
				Reason: err.Error(),
			})

			continue
		}

		valid = append(valid, e)
	}

	if len(valid) == 0 {
		if len(skipped) == 0 {
			return nil, nil, errors.New("no OTP accounts found in backup")
		}

		var b strings.Builder
		b.WriteString("no valid OTP accounts found in backup:")

		for _, s := range skipped {
			fmt.Fprintf(&b, "\n  %s: %s", s.Name, s.Reason)
		}

		return nil, skipped, errors.New(b.String())
	}

	return valid, skipped, nil
}

func detectFormat(data []byte) (string, error) {
	if vaultfile.IsEncrypted(data) {
		return FormatFob, nil
	}

	if isEncryptedAndOTP(data) || bytes.HasPrefix(data, []byte("[")) {
		return FormatAndOTP, nil
	}

	if isKeePassXCXML(data) {
		return FormatKeePassXC, nil
	}

	if !bytes.HasPrefix(data, []byte("{")) {
		if isKeePassXCCSV(data) {
			return FormatKeePassXC, nil
		}

		return FormatAuto, nil
	}

	//nolint:tagliatelle // Third-party backup schemas use mixed casing.
	var probe struct {
		Authenticators    jsontext.Value `json:"Authenticators"`
		DB                jsontext.Value `json:"db"`
		Header            jsontext.Value `json:"header"`
		Services          jsontext.Value `json:"services"`
		ServicesEncrypted string         `json:"servicesEncrypted"`
		Encrypted         *bool          `json:"encrypted"`
		Items             jsontext.Value `json:"items"`
		KDFParams         jsontext.Value `json:"kdfParams"`
		EncryptedData     string         `json:"encryptedData"`
		Tokens            jsontext.Value `json:"tokens"`
		Version           int            `json:"version"`
	}
	if unmarshalBackupJSON(data, &probe) != nil {
		return "", errors.New("invalid JSON backup")
	}

	switch {
	case len(probe.Authenticators) > 0:
		return FormatStratum, nil
	case len(probe.DB) > 0 || len(probe.Header) > 0:
		return FormatAegis, nil
	case len(probe.Services) > 0 || probe.ServicesEncrypted != "":
		return Format2FAS, nil
	case len(probe.KDFParams) > 0 || probe.EncryptedData != "":
		return FormatEnte, nil
	case len(probe.Tokens) > 0:
		return FormatFreeOTP, nil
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

func unmarshalBackupJSON(data []byte, v any) error {
	return json.Unmarshal(data, v, json.MatchCaseInsensitiveNames(true))
}

func marshalIndentedJSON(v any) ([]byte, error) {
	data, err := json.Marshal(v, jsontext.WithIndent("  "))
	if err != nil {
		return nil, err
	}

	return append(data, '\n'), nil
}

func parseTOTPValue(totp, title, username string) (account.Entry, bool, error) {
	if strings.HasPrefix(totp, "steam://") {
		entry := account.Entry{
			Issuer:  title,
			Account: username,
			Type:    account.TypeSteam,
			Secret:  strings.TrimPrefix(totp, "steam://"),
		}
		entry.ApplyDefaults()

		return entry, false, nil
	}

	if strings.HasPrefix(totp, "otpauth://") {
		o, err := parseBackupURI(totp)
		if errors.Is(err, otpauth.ErrUnsupportedType) {
			return account.Entry{}, true, nil
		}

		if err != nil {
			return account.Entry{}, false, err
		}

		o.Issuer = cmp.Or(o.Issuer, title)
		o.Account = cmp.Or(o.Account, username)

		return *o, false, nil
	}

	return account.Entry{
		Issuer:    title,
		Account:   username,
		Secret:    totp,
		Digits:    account.DefaultDigits,
		Period:    account.DefaultPeriod,
		Algorithm: account.AlgoSHA1,
	}, false, nil
}

func optionalParam(value *int, fallback int) int {
	if value == nil {
		return fallback
	}

	return *value
}
