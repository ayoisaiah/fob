package config

import (
	"fmt"
	"io"
	"os"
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

var (
	Stdin  io.Reader = os.Stdin
	Stdout io.Writer = os.Stdout
	Stderr io.Writer = os.Stderr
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

var cfg *Config

// Get returns the active configuration. It panics if Init has not been called.
func Get() *Config {
	if cfg == nil {
		panic("config is not initialized")
	}

	return cfg
}

func loadPaths() (*AppPaths, error) {
	vaultPath, err := resolveVaultPath()
	if err != nil {
		return nil, errResolvePath.Wrap(err)
	}

	if err := ensureSecureDir(filepath.Dir(vaultPath)); err != nil {
		return nil, err
	}

	configPath, err := xdg.ConfigFile(filepath.Join(AppName, ConfigFilename))
	if err != nil {
		return nil, errResolvePath.WithCtx("config").Wrap(err)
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

	cfg = c

	return c, nil
}
