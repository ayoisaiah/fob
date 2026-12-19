package config

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	DefaultVault = "default"
	vaultPrefix  = "vault-"
)

var validVaultName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// VaultPath returns the encrypted vault file path for name inside dir.
func VaultPath(dir, name string) string {
	if name == DefaultVault {
		return filepath.Join(dir, VaultFilename)
	}

	return filepath.Join(dir, vaultPrefix+name+".enc")
}

func normalizeVaultName(name string) (string, error) {
	name = strings.ToLower(name)
	if !validVaultName.MatchString(name) {
		return "", errors.New(
			"vault names must start with a letter or digit and contain up to 64 ASCII letters, digits, underscores or hyphens",
		)
	}

	return name, nil
}

// WithVault keeps the original vault path for the default vault.
func WithVault(name string) Option {
	return func(c *Config) error {
		normalized, err := normalizeVaultName(name)
		if err != nil {
			return err
		}

		c.VaultName = normalized
		c.Paths.Vault = VaultPath(filepath.Dir(c.Paths.Vault), normalized)

		return nil
	}
}

// VaultNames lists existing vaults without opening their contents.
func VaultNames() ([]string, error) {
	paths, err := loadPaths()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(filepath.Dir(paths.Vault))
	if err != nil {
		return nil, err
	}

	var names []string

	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}

		if name, ok := vaultName(entry.Name()); ok {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	return names, nil
}

func vaultName(filename string) (string, bool) {
	if filename == VaultFilename {
		return DefaultVault, true
	}

	stem, ok := strings.CutSuffix(filename, ".enc")
	if !ok {
		return "", false
	}

	name, ok := strings.CutPrefix(stem, vaultPrefix)

	return name, ok && name != DefaultVault && validVaultName.MatchString(name)
}

// IsVaultPath recognizes the active vault and reserved paths in its directory.
func (c *Config) IsVaultPath(path string) (bool, error) {
	// The active vault may itself be a symlink to a file outside the directory.
	output, err := os.Stat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	if err == nil {
		active, err := os.Stat(c.Paths.Vault)
		if err != nil {
			return false, err
		}

		if os.SameFile(output, active) {
			return true, nil
		}
	}

	dir, file := filepath.Split(path)
	if _, ok := vaultName(strings.ToLower(file)); !ok {
		return false, nil
	}

	// Compare directories by identity so aliases cannot bypass the check.
	dest, err := os.Stat(cmp.Or(dir, "."))
	if err != nil {
		return false, err
	}

	vaultDir, err := os.Stat(filepath.Dir(c.Paths.Vault))
	if err != nil {
		return false, err
	}

	return os.SameFile(dest, vaultDir), nil
}
