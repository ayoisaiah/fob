package config

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/adrg/xdg"

	"github.com/ayoisaiah/fob/internal/account"
)

const (
	privateDirMode        = 0o700
	AppName               = "fob"
	DefaultAutoLock       = 5 * time.Minute
	DefaultClipboardClear = 30 * time.Second
	DefaultSmartCopy      = 5 * time.Second
	VaultFilename         = "vault.enc"
	ConfigFilename        = "config.yaml"
)

// AppPaths holds the resolved file locations for the application.
type AppPaths struct {
	Vault  string
	Config string
}

type (
	Config struct {
		Paths                 *AppPaths      `mapstructure:"-"`
		New                   *account.Entry `mapstructure:"defaults"`
		VaultName             string         `mapstructure:"-"`
		DefaultVaultName      string         `mapstructure:"default_vault"`
		AutoLock              time.Duration  `mapstructure:"-"`
		ClipboardClear        time.Duration  `mapstructure:"-"`
		SmartCopy             time.Duration  `mapstructure:"-"`
		Force                 bool           `mapstructure:"-"`
		ImportedFromClipboard bool           `mapstructure:"-"`
		Icons                 bool           `mapstructure:"icons"`
		SearchOnStart         bool           `mapstructure:"search_on_start"`
		PrivacyMode           bool           `mapstructure:"privacy_mode"`
	}

	// Option is a function that modifies Config.
	Option func(*Config) error
)

func loadPaths() (*AppPaths, error) {
	vaultPath, err := resolveVaultPath()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errResolvePath, err)
	}

	if err := ensureSecureDir(filepath.Dir(vaultPath)); err != nil {
		return nil, err
	}

	configPath, err := xdg.ConfigFile(filepath.Join(AppName, ConfigFilename))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errResolvePath, err)
	}

	return &AppPaths{
		Vault:  vaultPath,
		Config: configPath,
	}, nil
}

// Init creates a new Config with default values and applies options.
func Init(opts ...Option) (*Config, error) {
	c := &Config{
		New: &account.Entry{}, VaultName: DefaultVault, AutoLock: DefaultAutoLock,
		ClipboardClear: DefaultClipboardClear, SmartCopy: DefaultSmartCopy,
	}

	paths, err := loadPaths()
	if err != nil {
		return nil, err
	}

	c.Paths = paths

	for _, opt := range opts {
		if err := opt(c); err != nil {
			return nil, err
		}
	}

	return c, nil
}
