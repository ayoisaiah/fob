package config

import (
	"fmt"
	"path/filepath"
	"time"
	"unicode/utf8"

	"github.com/adrg/xdg"
)

const (
	maxIssuerLength       = 32
	maxAccountLength      = 64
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

type NewOpts struct {
	CreatedAt             time.Time
	Issuer                string
	Account               string
	Type                  OTPType `mapstructure:"type"`
	Secret                string
	Algorithm             Algorithm `mapstructure:"algorithm"`
	Digits                int       `mapstructure:"digits"`
	Period                int       `mapstructure:"period"`
	Pinned                bool
	Force                 bool
	ImportedFromClipboard bool
}

// ValidateLabelLength counts Unicode characters, not UTF-8 bytes.
func ValidateLabelLength(issuer, account string) error {
	if utf8.RuneCountInString(issuer) > maxIssuerLength {
		return fmt.Errorf("issuer cannot exceed %d characters", maxIssuerLength)
	}

	if utf8.RuneCountInString(account) > maxAccountLength {
		return fmt.Errorf("account cannot exceed %d characters", maxAccountLength)
	}

	return nil
}

// NeedsInteraction returns true if the minimum required data is missing,
// signaling that the CLI should enter interactive mode.
func (o *NewOpts) NeedsInteraction() bool {
	return o.Issuer == "" || o.Secret == ""
}

func (o *NewOpts) Label() string {
	if o.Account == "" {
		return o.Issuer
	}

	return fmt.Sprintf("%s:%s", o.Issuer, o.Account)
}

type (
	Config struct {
		Paths            *AppPaths     `mapstructure:"-"`
		New              *NewOpts      `mapstructure:"defaults"`
		VaultName        string        `mapstructure:"-"`
		DefaultVaultName string        `mapstructure:"default_vault"`
		AutoLock         time.Duration `mapstructure:"-"`
		ClipboardClear   time.Duration `mapstructure:"-"`
		SmartCopy        time.Duration `mapstructure:"-"`
		Icons            bool          `mapstructure:"icons"`
		SearchOnStart    bool          `mapstructure:"search_on_start"`
		PrivacyMode      bool          `mapstructure:"privacy_mode"`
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
		New: &NewOpts{}, VaultName: DefaultVault, AutoLock: DefaultAutoLock,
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
