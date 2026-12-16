package config

import (
	"fmt"
	"strings"
)

// BackupFormat identifies an import or export serialization format.
type BackupFormat string

const (
	FormatAuto      BackupFormat = "auto"
	FormatOTPAuth   BackupFormat = "otpauth"
	FormatStratum   BackupFormat = "stratum"
	FormatAegis     BackupFormat = "aegis"
	Format2FAS      BackupFormat = "2fas"
	FormatGoogle    BackupFormat = "google"
	FormatBitwarden BackupFormat = "bitwarden"
	FormatFob       BackupFormat = "fob"
)

// SupportsEncryption reports whether the backup format supports encrypted export.
func (f BackupFormat) SupportsEncryption() bool {
	return f == FormatFob || f == FormatAegis
}

// ExportFormats returns the supported export formats in canonical display order.
func ExportFormats() []BackupFormat {
	return []BackupFormat{
		FormatOTPAuth,
		FormatStratum,
		FormatAegis,
		Format2FAS,
		FormatGoogle,
		FormatBitwarden,
		FormatFob,
	}
}

// ParseBackupFormat normalizes a user-supplied format name or alias.
// When allowAuto is true, empty string or "auto" resolves to FormatAuto.
func ParseBackupFormat(raw string, allowAuto bool) (BackupFormat, error) {
	norm := strings.ToLower(strings.TrimSpace(raw))
	if norm == "" || norm == string(FormatAuto) {
		if allowAuto {
			return FormatAuto, nil
		}

		return "", fmt.Errorf("backup format is required (one of: %s)", formatList())
	}

	switch norm {
	case string(FormatOTPAuth), "uri", "uris":
		return FormatOTPAuth, nil
	case string(FormatStratum), "authenticator-pro", "authenticatorpro":
		return FormatStratum, nil
	case string(FormatAegis):
		return FormatAegis, nil
	case string(Format2FAS), "twofas":
		return Format2FAS, nil
	case string(FormatGoogle), "google-auth", "otpauth-migration":
		return FormatGoogle, nil
	case string(FormatBitwarden):
		return FormatBitwarden, nil
	case string(FormatFob):
		return FormatFob, nil
	default:
		return "", fmt.Errorf("unsupported backup format %q (supported: %s)", raw, formatList())
	}
}

func formatList() string {
	formats := ExportFormats()

	names := make([]string, len(formats))
	for i, f := range formats {
		names[i] = string(f)
	}

	return strings.Join(names, ", ")
}
