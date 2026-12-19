package backup

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

var otpauthFormat = Format{
	Name:    FormatOTPAuth,
	Aliases: []string{"uri", "uris"},
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, int, error) {
		return parseLineBackup(data, FormatOTPAuth)
	},
	Write: func(entries []account.Entry) ([]byte, error) {
		return formatOTPAuthBackup(entries), nil
	},
}

func formatOTPAuthBackup(entries []account.Entry) []byte {
	if len(entries) == 0 {
		return nil
	}

	lines := make([]string, len(entries))
	for i := range entries {
		lines[i] = otpauth.FormatURI(&entries[i])
	}

	return []byte(strings.Join(lines, "\n") + "\n")
}

func parseLineBackup(data []byte, format string) ([]account.Entry, int, error) {
	var entries []account.Entry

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
				return nil, 0, fmt.Errorf("line %d: %w", lineNum, otpauth.ErrInvalidScheme)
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
		if errors.Is(err, otpauth.ErrUnsupportedType) {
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

func parseBackupURI(uri string) (*account.Entry, error) {
	entry, err := otpauth.ParseURI(uri)
	if err != nil {
		return nil, err
	}

	entry.Digits = cmp.Or(entry.Digits, account.DefaultDigits)
	entry.Period = cmp.Or(entry.Period, account.DefaultPeriod)

	return entry, nil
}
