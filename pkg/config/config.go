package config

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/adrg/xdg"
)

const (
	AppName        = "fob"
	VaultFilename  = "vault.enc"
	ConfigFilename = "config.yaml"
	KeyFilename    = "master.key"
)

var (
	Stdin  io.Reader = os.Stdin
	Stdout io.Writer = os.Stdout
	Stderr io.Writer = os.Stderr
)

// AppPaths holds the resolved file locations for the application.
type AppPaths struct {
	Vault  string
	Key    string
	Config string
}

type NewOpts struct {
	Issuer    string
	Account   string
	Type      OTPType
	Secret    string
	Digits    int       `mapstructure:"digits"`
	Period    int       `mapstructure:"period"`
	Counter   int       `mapstructure:"counter"` // for HOTP
	Algorithm Algorithm `mapstructure:"algorithm"`
	Force     bool
}

// NeedsInteraction returns true if the minimum required data is missing,
// signaling that the CLI should enter interactive mode.
func (o *NewOpts) NeedsInteraction() bool {
	if o.Issuer == "" || o.Secret == "" {
		return true
	}

	return false
}

func (o *NewOpts) Label() string {
	if o.Account == "" {
		return o.Issuer
	}

	return fmt.Sprintf("%s:%s", o.Issuer, o.Account)
}

type (
	Config struct {
		// Paths are resolved at runtime
		Paths *AppPaths
		New   *NewOpts `mapstructure:"defaults"`
	}

	// Option is a function that modifies Config.
	Option func(*Config) error
)

var (
	cfg  *Config
	once sync.Once
)

// Get returns the app paths. It panics on the first run if configuration
// fails.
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

	keyPath, err := xdg.DataFile(filepath.Join(AppName, KeyFilename))
	if err != nil {
		return nil, errResolvePath.Wrap(err)
	}

	if err = ensureSecureDir(filepath.Dir(vaultPath)); err != nil {
		return nil, err
	}

	configPath, err := xdg.ConfigFile(filepath.Join(AppName, ConfigFilename))
	if err != nil {
		return nil, errResolvePath.WithCtx("config").Wrap(err)
	}

	return &AppPaths{
		Vault:  vaultPath,
		Key:    keyPath,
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
		if mkdirErr := os.MkdirAll(path, 0o700); mkdirErr != nil {
			return errCreateConfigDir.WithCtx(path).Wrap(mkdirErr)
		}
		return nil
	}

	return errCheckConfigDir.WithCtx(path).Wrap(err)
}

// Init creates a new Config with default values and applies options.
func Init(opts ...Option) *Config {
	once.Do(func() {
		cfg = &Config{}

		paths, err := loadPaths()
		if err != nil {
			log.Fatal(err) // FIXME: improve error handling
		}

		cfg.Paths = paths

		for _, opt := range opts {
			if err := opt(cfg); err != nil {
				log.Fatal(err) // FIXME: error handling
			}
		}
	})

	// if err := cfg.Validate(); err != nil {
	// 	return nil, fmt.Errorf("config validation error: %w", err)
	// }
	return cfg
}
