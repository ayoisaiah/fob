package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/adrg/xdg"
	"github.com/spf13/viper"

	"github.com/ayoisaiah/fob/internal/account"
)

const (
	privateDirMode        = 0o700
	AppName               = "fob"
	DefaultAutoLock       = 5 * time.Minute
	DefaultClipboardClear = 30 * time.Second
	DefaultMinValidity    = 5 * time.Second
	ThemeAuto             = "auto"
	ThemeDark             = "dark"
	ThemeLight            = "light"
	VaultFilename         = "vault.enc"
	ConfigFilename        = "config.yaml"
)

var (
	errResolvePath     = errors.New("could not resolve path")
	errCreateConfigDir = errors.New("failed to create config directory")
	errCheckConfigDir  = errors.New("failed to check config directory")
	errWriteConfig     = errors.New("writing default config failed")
	errReadConfig      = errors.New("reading config file failed")
)

// AppPaths holds the resolved file locations for the application.
type AppPaths struct {
	Vault  string
	Config string
}

// Config holds application settings and resolved paths.
type Config struct {
	Paths            *AppPaths     `mapstructure:"-"`
	VaultName        string        `mapstructure:"-"`
	DefaultVaultName string        `mapstructure:"default_vault"`
	Theme            string        `mapstructure:"theme"`
	Defaults         account.Entry `mapstructure:"defaults"`
	AutoLock         time.Duration `mapstructure:"auto_lock"`
	ClipboardClear   time.Duration `mapstructure:"clipboard_clear"`
	MinValidity      time.Duration `mapstructure:"min_validity"`
	Icons            bool          `mapstructure:"icons"`
	SearchOnStart    bool          `mapstructure:"search_on_start"`
	PrivacyMode      bool          `mapstructure:"privacy_mode"`
}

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

// Load resolves paths, reads config.yaml if present, validates all settings,
// and selects vaultName (or default_vault from config when vaultName is empty).
func Load(vaultName string) (*Config, error) {
	paths, err := loadPaths()
	if err != nil {
		return nil, err
	}

	c := &Config{
		Paths:          paths,
		VaultName:      DefaultVault,
		Theme:          ThemeAuto,
		AutoLock:       DefaultAutoLock,
		ClipboardClear: DefaultClipboardClear,
		MinValidity:    DefaultMinValidity,
		Defaults: account.Entry{
			Algorithm: account.AlgoSHA1,
			Digits:    account.DefaultDigits,
			Period:    account.DefaultPeriod,
		},
	}

	v := viper.New()
	v.SetConfigFile(paths.Config)
	v.SetConfigType("yaml")
	setupViper(v)

	if err := v.ReadInConfig(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w: %w", errReadConfig, err)
	}

	if err := v.Unmarshal(c); err != nil {
		return nil, fmt.Errorf("%w: %w", errReadConfig, err)
	}

	if err := validateDurations(c); err != nil {
		return nil, err
	}

	theme, err := normalizeTheme(c.Theme)
	if err != nil {
		return nil, err
	}

	c.Theme = theme

	defaultVault := strings.TrimSpace(c.DefaultVaultName)
	if defaultVault == "" {
		defaultVault = DefaultVault
	}

	normalizedDefault, err := normalizeVaultName(defaultVault)
	if err != nil {
		return nil, fmt.Errorf("invalid config default_vault: %w", err)
	}

	c.DefaultVaultName = normalizedDefault

	selected := normalizedDefault
	if vaultName != "" {
		selected, err = normalizeVaultName(vaultName)
		if err != nil {
			return nil, err
		}
	}

	c.VaultName = selected
	c.Paths.Vault = VaultPath(filepath.Dir(paths.Vault), selected)

	if err := validateDefaults(&c.Defaults); err != nil {
		return nil, err
	}

	return c, nil
}

// EnsureConfigFile creates a default config.yaml at path if it does not exist.
// It returns true when a new file was written.
func EnsureConfigFile(path string) (bool, error) {
	if _, err := os.Stat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("%w: %w", errReadConfig, err)
	}

	if err := os.MkdirAll(filepath.Dir(path), privateDirMode); err != nil {
		return false, fmt.Errorf("%w: %w", errWriteConfig, err)
	}

	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")
	setupViper(v)

	if err := v.WriteConfig(); err != nil {
		return false, fmt.Errorf("%w: %w", errWriteConfig, err)
	}

	return true, nil
}

func setupViper(v *viper.Viper) {
	v.SetDefault("default_vault", DefaultVault)
	v.SetDefault("theme", ThemeAuto)
	v.SetDefault("icons", true)
	v.SetDefault("search_on_start", false)
	v.SetDefault("privacy_mode", false)
	v.SetDefault("auto_lock", DefaultAutoLock.String())
	v.SetDefault("clipboard_clear", DefaultClipboardClear.String())
	v.SetDefault("min_validity", DefaultMinValidity.String())
	v.SetDefault("defaults.digits", account.DefaultDigits)
	v.SetDefault("defaults.period", account.DefaultPeriod)
	v.SetDefault("defaults.algorithm", account.AlgoSHA1)
}

func normalizeTheme(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", ThemeAuto:
		return ThemeAuto, nil
	case ThemeDark:
		return ThemeDark, nil
	case ThemeLight:
		return ThemeLight, nil
	default:
		return "", fmt.Errorf(
			"invalid config theme %q: must be one of %s, %s, or %s",
			raw,
			ThemeAuto,
			ThemeDark,
			ThemeLight,
		)
	}
}

func validateDurations(c *Config) error {
	for _, tc := range []struct {
		name    string
		example string
		val     time.Duration
	}{
		{"auto_lock", "5m", c.AutoLock},
		{"clipboard_clear", "30s", c.ClipboardClear},
		{"min_validity", "5s", c.MinValidity},
	} {
		if tc.val < 0 {
			return fmt.Errorf(
				"%s must be a duration such as %s or 0 to disable",
				tc.name,
				tc.example,
			)
		}
	}

	return nil
}

func validateDefaults(o *account.Entry) error {
	if o.Digits < 6 || o.Digits > 8 {
		return fmt.Errorf("invalid config defaults.digits (%d): must be between 6 and 8", o.Digits)
	}

	if o.Period <= 0 {
		return fmt.Errorf("invalid config defaults.period (%d): must be greater than 0", o.Period)
	}

	algo, err := account.ParseAlgorithm(string(o.Algorithm))
	if err != nil {
		return fmt.Errorf("invalid config defaults.algorithm: %w", err)
	}

	o.Algorithm = algo

	return nil
}
