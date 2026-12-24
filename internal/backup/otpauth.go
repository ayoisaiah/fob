package backup

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

var otpauthFormat = Format{
	Name:    FormatOTPAuth,
	Aliases: []string{"uri"},
	Types:   allOTPTypes,
	Parse: func(data []byte, _ PasswordFunc) ([]account.Entry, []SkippedEntry, error) {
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

func parseLineBackup(data []byte, format string) ([]account.Entry, []SkippedEntry, error) {
	var (
		entries []account.Entry
		skipped []SkippedEntry
	)

	batches := make(map[uint64]migrationBatch)
	lineNum := 0

	for line := range bytes.SplitSeq(data, []byte("\n")) {
		lineNum++

		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}

		if bytes.HasPrefix(line, []byte("otpauth-migration://")) {
			if format == FormatOTPAuth {
				skipped = append(skipped, SkippedEntry{
					Name:   fmt.Sprintf("line %d", lineNum),
					Reason: otpauth.ErrInvalidScheme.Error(),
				})

				continue
			}

			batch, batchSkipped, err := parseGoogleMigrationURI(string(line), batches)
			if err != nil {
				return nil, nil, fmt.Errorf("line %d: %w", lineNum, err)
			}

			entries = append(entries, batch...)
			skipped = append(skipped, batchSkipped...)

			continue
		}

		if format == FormatGoogle {
			return nil, nil, fmt.Errorf("line %d: %w", lineNum, errInvalidMigrationURI)
		}

		o, err := parseBackupURI(string(line))
		if err != nil {
			skipped = append(skipped, SkippedEntry{
				Name:   fmt.Sprintf("line %d", lineNum),
				Reason: err.Error(),
			})

			continue
		}

		entries = append(entries, *o)
	}

	for _, batch := range batches {
		if uint64(len(batch.seen)) != batch.size {
			return nil, nil, fmt.Errorf(
				"incomplete Google migration batch: received %d of %d parts",
				len(batch.seen),
				batch.size,
			)
		}
	}

	if len(entries) == 0 && len(skipped) > 0 {
		return nil, skipped, errors.New("no valid OTP accounts found in backup")
	}

	return entries, skipped, nil
}

func parseBackupURI(uri string) (*account.Entry, error) {
	entry, err := otpauth.ParseURI(uri)
	if err != nil {
		return nil, err
	}

	entry.ApplyDefaults()

	return entry, nil
}
