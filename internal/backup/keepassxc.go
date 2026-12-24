package backup

import (
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

var keePassXCFormat = Format{
	Name:    FormatKeePassXC,
	Aliases: []string{"keepass"},
	Types:   []account.Type{account.TypeTOTP, account.TypeSteam},
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, []SkippedEntry, error) {
		return parseKeePassXCBackup(data)
	},
	Write: formatKeePassXCCSV,
}

func parseKeePassXCBackup(data []byte) ([]account.Entry, []SkippedEntry, error) {
	if isKeePassXCXML(data) {
		return parseKeePassXCXML(data)
	}

	return parseKeePassXCCSV(data)
}

func isKeePassXCXML(data []byte) bool {
	return bytes.HasPrefix(data, []byte("<?xml")) ||
		bytes.HasPrefix(data, []byte("<KeePassFile"))
}

func isKeePassXCCSV(data []byte) bool {
	if bytes.HasPrefix(data, []byte("otpauth://")) ||
		bytes.HasPrefix(data, []byte("otpauth-migration://")) {
		return false
	}

	line, _, _ := bytes.Cut(data, []byte("\n"))
	r := csv.NewReader(bytes.NewReader(line))

	header, err := r.Read()
	if err != nil || len(header) < 2 {
		return false
	}

	for _, col := range header {
		if strings.EqualFold(strings.TrimSpace(col), "totp") {
			return true
		}
	}

	return false
}

func parseKeePassXCCSV(data []byte) ([]account.Entry, []SkippedEntry, error) {
	r := csv.NewReader(bytes.NewReader(data))

	header, err := r.Read()
	if err != nil {
		return nil, nil, errors.New("invalid KeePassXC CSV backup")
	}

	colIndex := make(map[string]int, len(header))
	for i, col := range header {
		colIndex[strings.ToLower(strings.TrimSpace(col))] = i
	}

	totpIdx, ok := colIndex["totp"]
	if !ok {
		return nil, nil, errors.New("KeePassXC CSV backup is missing TOTP column")
	}

	titleIdx, hasTitle := colIndex["title"]
	userIdx, hasUser := colIndex["username"]

	var (
		entries []account.Entry
		skipped []SkippedEntry
	)

	rowNum := 1

	for {
		row, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, nil, fmt.Errorf("row %d: invalid KeePassXC CSV backup", rowNum+1)
		}

		rowNum++

		if totpIdx >= len(row) {
			continue
		}

		totp := strings.TrimSpace(row[totpIdx])
		if totp == "" {
			continue
		}

		var title, username string
		if hasTitle && titleIdx < len(row) {
			title = strings.TrimSpace(row[titleIdx])
		}

		if hasUser && userIdx < len(row) {
			username = strings.TrimSpace(row[userIdx])
		}

		entry, skip, err := parseTOTPValue(totp, title, username)
		if err != nil {
			skipped = append(skipped, SkippedEntry{
				Name:   entryName(title, username, rowNum),
				Reason: err.Error(),
			})

			continue
		}

		if skip {
			skipped = append(skipped, SkippedEntry{
				Name:   entryName(title, username, rowNum),
				Reason: unsupportedOTPType,
			})

			continue
		}

		entries = append(entries, entry)
	}

	return entries, skipped, nil
}

type keePassXMLFile struct {
	Meta struct {
		RecycleBinUUID string `xml:"RecycleBinUUID"`
	} `xml:"Meta"`
	Root struct {
		Group keePassXMLGroup `xml:"Group"`
	} `xml:"Root"`
}

type keePassXMLGroup struct {
	UUID    string            `xml:"UUID"`
	Entries []keePassXMLEntry `xml:"Entry"`
	Groups  []keePassXMLGroup `xml:"Group"`
}

type keePassXMLEntry struct {
	Strings []struct {
		Key   string `xml:"Key"`
		Value string `xml:"Value"`
	} `xml:"String"`
}

func parseKeePassXCXML(data []byte) ([]account.Entry, []SkippedEntry, error) {
	var file keePassXMLFile
	if xml.Unmarshal(data, &file) != nil {
		return nil, nil, errors.New("invalid KeePassXC XML backup")
	}

	var (
		entries []account.Entry
		skipped []SkippedEntry
	)

	recycleBinUUID := strings.TrimSpace(file.Meta.RecycleBinUUID)
	collectKeePassXMLGroup(&file.Root.Group, recycleBinUUID, &entries, &skipped)

	return entries, skipped, nil
}

func collectKeePassXMLGroup(
	group *keePassXMLGroup,
	recycleBinUUID string,
	entries *[]account.Entry,
	skipped *[]SkippedEntry,
) {
	if recycleBinUUID != "" && strings.TrimSpace(group.UUID) == recycleBinUUID {
		return
	}

	for i := range group.Entries {
		entry, ok, skipEntry, err := parseKeePassXMLEntry(&group.Entries[i], i+1)
		if err != nil {
			*skipped = append(*skipped, SkippedEntry{
				Name:   skipEntry,
				Reason: err.Error(),
			})

			continue
		}

		if skipEntry != "" {
			*skipped = append(*skipped, SkippedEntry{
				Name:   skipEntry,
				Reason: unsupportedOTPType,
			})

			continue
		}

		if ok {
			*entries = append(*entries, entry)
		}
	}

	for i := range group.Groups {
		collectKeePassXMLGroup(&group.Groups[i], recycleBinUUID, entries, skipped)
	}
}

func parseKeePassXMLEntry(
	e *keePassXMLEntry,
	index int,
) (entry account.Entry, ok bool, skipName string, err error) {
	fields := make(map[string]string, len(e.Strings))
	for _, s := range e.Strings {
		fields[s.Key] = strings.TrimSpace(s.Value)
	}

	title := fields["Title"]
	username := fields["UserName"]
	name := entryName(title, username, index)

	if otp := fields["otp"]; otp != "" {
		entry, skip, err := parseTOTPValue(otp, title, username)
		if err != nil {
			return account.Entry{}, false, name, err
		}

		if skip {
			return account.Entry{}, false, name, nil
		}

		return entry, true, "", nil
	}

	secret := fields["TimeOtp-Secret-Base32"]
	if secret == "" {
		if fields["TimeOtp-Secret-Hex"] != "" {
			return account.Entry{}, false, name, errors.New("unsupported hex secret encoding")
		}

		if fields["TimeOtp-Secret-Base64"] != "" {
			return account.Entry{}, false, name, errors.New("unsupported Base64 secret encoding")
		}

		for k, v := range fields {
			if strings.HasPrefix(k, "HmacOtp-") && v != "" {
				return account.Entry{}, false, name, nil
			}
		}

		return account.Entry{}, false, "", nil
	}

	digits := account.DefaultDigits

	if raw := fields["TimeOtp-Length"]; raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			return account.Entry{}, false, name, errors.New("invalid TimeOtp-Length")
		}

		digits = v
	}

	period := account.DefaultPeriod

	if raw := fields["TimeOtp-Period"]; raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			return account.Entry{}, false, name, errors.New("invalid TimeOtp-Period")
		}

		period = v
	}

	var algo account.Algorithm

	if raw := fields["TimeOtp-Algorithm"]; raw != "" {
		var err error

		algo, err = account.ParseAlgorithm(strings.TrimPrefix(raw, "HMAC-"))
		if err != nil {
			return account.Entry{}, false, name, err
		}
	}

	return account.Entry{
		Issuer:    title,
		Account:   username,
		Secret:    secret,
		Digits:    digits,
		Period:    period,
		Algorithm: algo,
	}, true, "", nil
}

func formatKeePassXCCSV(entries []account.Entry) ([]byte, error) {
	var buf bytes.Buffer

	w := csv.NewWriter(&buf)
	header := []string{
		"Group",
		"Title",
		"Username",
		"Password",
		"URL",
		"Notes",
		totpType,
		"Icon",
		"Last Modified",
		"Created",
	}

	if err := w.Write(header); err != nil {
		return nil, fmt.Errorf("write KeePassXC CSV header: %w", err)
	}

	for i := range entries {
		e := &entries[i]

		uri := otpauth.FormatURI(e)
		if e.EffectiveType() == account.TypeSteam {
			uri = strings.Replace(uri, "otpauth://steam/", "otpauth://totp/", 1) + "&encoder=steam"
		}

		row := []string{
			"Root",
			e.Issuer,
			e.Account,
			"",
			"",
			"",
			uri,
			"0",
			"",
			"",
		}

		if err := w.Write(row); err != nil {
			return nil, fmt.Errorf("write KeePassXC CSV row: %w", err)
		}
	}

	w.Flush()

	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("flush KeePassXC CSV: %w", err)
	}

	return buf.Bytes(), nil
}
