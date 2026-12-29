package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/adrg/xdg"
	"go.yaml.in/yaml/v3"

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

// AppPaths holds the resolved file locations for the application.
type AppPaths struct {
	Vault  string
	Config string
}

// Config holds application settings and resolved paths.
type Config struct {
	CreationError    error // Non-fatal when a missing config cannot be created due to permissions.
	Paths            *AppPaths
	VaultName        string
	DefaultVaultName string
	Theme            string
	Defaults         account.Entry
	AutoLock         time.Duration
	ClipboardClear   time.Duration
	MinValidity      time.Duration
	Created          bool
	Icons            bool
	SearchOnStart    bool
	PrivacyMode      bool
}

type rawDefaults struct {
	Algorithm string `yaml:"algorithm"`
	Digits    int    `yaml:"digits"`
	Period    int    `yaml:"period"`
}

//nolint:tagliatelle // Config file uses snake_case keys.
type rawConfig struct {
	DefaultVault   string       `yaml:"default_vault"`
	Theme          string       `yaml:"theme"`
	Defaults       rawDefaults  `yaml:"defaults"`
	AutoLock       yamlDuration `yaml:"auto_lock"`
	ClipboardClear yamlDuration `yaml:"clipboard_clear"`
	MinValidity    yamlDuration `yaml:"min_validity"`
	Icons          bool         `yaml:"icons"`
	SearchOnStart  bool         `yaml:"search_on_start"`
	PrivacyMode    bool         `yaml:"privacy_mode"`
}

type yamlDuration time.Duration

func (d *yamlDuration) UnmarshalYAML(value *yaml.Node) error {
	var raw string
	if err := value.Decode(&raw); err != nil {
		return err
	}

	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "0" {
		*d = 0
		return nil
	}

	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return err
	}

	*d = yamlDuration(parsed)

	return nil
}

// lowercaseMappingKeys preserves Viper's case-insensitive key matching.
func lowercaseMappingKeys(node *yaml.Node) {
	if node == nil {
		return
	}

	if node.Kind == yaml.MappingNode {
		for i := 0; i < len(node.Content); i += 2 {
			node.Content[i].Value = strings.ToLower(node.Content[i].Value)
			lowercaseMappingKeys(node.Content[i+1])
		}

		return
	}

	for _, child := range node.Content {
		lowercaseMappingKeys(child)
	}
}

// Path returns the path to config.yaml without reading or creating it.
func Path() string {
	return filepath.Join(xdg.ConfigHome, AppName, ConfigFilename)
}

// EnsureFile creates config.yaml with default settings if it does not exist,
// without reading or validating an existing file.
func EnsureFile() (string, error) {
	path := Path()
	if _, err := createConfigFile(path); err != nil {
		return path, err
	}

	return path, nil
}

// CheckVaultDir validates the vault directory without reading config.yaml or creating directories.
func CheckVaultDir() error {
	_, err := loadPaths()

	return err
}

func loadPaths() (*AppPaths, error) {
	vaultPath, err := resolveVaultPath()
	if err != nil {
		return nil, fmt.Errorf("could not resolve path: %w", err)
	}

	if err := checkSecureDir(filepath.Dir(vaultPath)); err != nil {
		return nil, err
	}

	return &AppPaths{
		Vault:  vaultPath,
		Config: Path(),
	}, nil
}

// Load reads the configuration, creating config.yaml with defaults if missing.
func Load(vaultName string) (*Config, error) {
	paths, err := loadPaths()
	if err != nil {
		return nil, err
	}

	raw := rawConfig{
		DefaultVault:   DefaultVault,
		Theme:          ThemeAuto,
		Icons:          true,
		AutoLock:       yamlDuration(DefaultAutoLock),
		ClipboardClear: yamlDuration(DefaultClipboardClear),
		MinValidity:    yamlDuration(DefaultMinValidity),
		Defaults: rawDefaults{
			Algorithm: string(account.AlgoSHA1),
			Digits:    account.DefaultDigits,
			Period:    account.DefaultPeriod,
		},
	}

	var (
		created     bool
		creationErr error
	)

	data, err := os.ReadFile(paths.Config)
	if errors.Is(err, os.ErrNotExist) {
		created, creationErr = createConfigFile(paths.Config)
		if creationErr != nil && !errors.Is(creationErr, os.ErrPermission) &&
			!errors.Is(creationErr, syscall.EROFS) {
			return nil, creationErr
		}

		// Use defaults only if the file is still missing after the creation attempt.
		data, err = os.ReadFile(paths.Config)
		if creationErr != nil && errors.Is(err, os.ErrNotExist) {
			err = nil
		} else {
			creationErr = nil
		}
	}

	if err != nil {
		return nil, fmt.Errorf("reading config file failed: %w", err)
	}

	if strings.TrimSpace(string(data)) != "" {
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil, fmt.Errorf("reading config file failed: %w", err)
		}

		if doc.Kind != 0 {
			lowercaseMappingKeys(&doc)

			if err := doc.Decode(&raw); err != nil {
				return nil, fmt.Errorf("reading config file failed: %w", err)
			}
		}
	}

	c := &Config{
		Created:          created,
		CreationError:    creationErr,
		Paths:            paths,
		VaultName:        DefaultVault,
		DefaultVaultName: raw.DefaultVault,
		Theme:            raw.Theme,
		AutoLock:         time.Duration(raw.AutoLock),
		ClipboardClear:   time.Duration(raw.ClipboardClear),
		MinValidity:      time.Duration(raw.MinValidity),
		Icons:            raw.Icons,
		SearchOnStart:    raw.SearchOnStart,
		PrivacyMode:      raw.PrivacyMode,
		Defaults: account.Entry{
			Algorithm: account.Algorithm(raw.Defaults.Algorithm),
			Digits:    raw.Defaults.Digits,
			Period:    raw.Defaults.Period,
		},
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

func createConfigFile(path string) (bool, error) {
	if err := os.MkdirAll(filepath.Dir(path), privateDirMode); err != nil {
		return false, fmt.Errorf("writing default config failed: %w", err)
	}

	const defaultConfigFilePerm = 0o600

	defaultYAML := fmt.Sprintf(
		"auto_lock: %s\n"+
			"clipboard_clear: %s\n"+
			"default_vault: %s\n"+
			"defaults:\n"+
			"  algorithm: %s\n"+
			"  digits: %d\n"+
			"  period: %d\n"+
			"icons: true\n"+
			"min_validity: %s\n"+
			"privacy_mode: false\n"+
			"search_on_start: false\n"+
			"theme: %s\n",
		DefaultAutoLock,
		DefaultClipboardClear,
		DefaultVault,
		account.AlgoSHA1,
		account.DefaultDigits,
		account.DefaultPeriod,
		DefaultMinValidity,
		ThemeAuto,
	)

	// Another process may have created the file since Load checked it.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, defaultConfigFilePerm)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("writing default config failed: %w", err)
	}

	_, writeErr := file.WriteString(defaultYAML)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return false, fmt.Errorf(
			"writing default config failed: %w",
			errors.Join(err, os.Remove(path)),
		)
	}

	return true, nil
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
