package config

import (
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

// WithVault keeps the original vault path for the default vault.
func WithVault(name string) Option {
	return func(c *Config) error {
		name = strings.ToLower(name)
		if !validVaultName.MatchString(name) {
			return errors.New(
				"vault names must start with a letter or digit and contain up to 64 ASCII letters, digits, underscores or hyphens",
			)
		}

		c.VaultName = name
		if name != DefaultVault {
			c.Paths.Vault = filepath.Join(filepath.Dir(c.Paths.Vault), vaultPrefix+name+".enc")
		}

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

		if entry.Name() == VaultFilename {
			names = append(names, DefaultVault)
			continue
		}

		stem, ok := strings.CutSuffix(entry.Name(), ".enc")
		if !ok {
			continue
		}

		name, ok := strings.CutPrefix(stem, vaultPrefix)
		if ok && name != DefaultVault && validVaultName.MatchString(name) {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	return names, nil
}
