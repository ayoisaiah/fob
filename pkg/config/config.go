package config

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/adrg/xdg"
)

const (
	privateDirMode        = 0o700
	AppName               = "fob"
	DefaultAutoLock       = 5 * time.Minute
	DefaultClipboardClear = 60 * time.Second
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
		Paths          *AppPaths     `mapstructure:"-"`
		New            *NewOpts      `mapstructure:"defaults"`
		VaultName      string        `mapstructure:"-"`
		AutoLock       time.Duration `mapstructure:"-"`
		ClipboardClear time.Duration `mapstructure:"-"`
		Icons          bool          `mapstructure:"icons"`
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
	vaultPath, err := xdg.DataFile(filepath.Join(AppName, VaultFilename))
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

func ensureSecureDir(path string) error {
	info, err := os.Stat(path)
	if err == nil {
		mode := info.Mode().Perm()
		if mode&0o077 != 0 {
			return errInsecurePermissions.WithCtx(map[string]any{
				"path":    path,
				"current": fmt.Sprintf("%#o", mode),
			})
		}

		return nil
	}

	if os.IsNotExist(err) {
		if mkdirErr := os.MkdirAll(path, privateDirMode); mkdirErr != nil {
			return errCreateConfigDir.WithCtx(path).Wrap(mkdirErr)
		}

		return nil
	}

	return errCheckConfigDir.WithCtx(path).Wrap(err)
}

// Init creates a new Config with default values and applies options.
func Init(opts ...Option) (*Config, error) {
	c := &Config{
		New: &NewOpts{}, VaultName: DefaultVault, AutoLock: DefaultAutoLock,
		ClipboardClear: DefaultClipboardClear,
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
