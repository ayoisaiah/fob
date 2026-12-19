package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/viper"
)

const (
	keyDigits    = "defaults.digits"
	keyAlgorithm = "defaults.algorithm"
	keyPeriod    = "defaults.period"
	keyType      = "defaults.type"
)

const (
	defaultPeriod = 30
	defaultDigits = 6
)

// WithViperConfig returns an Option that loads configuration from Viper.
func WithViperConfig() Option {
	return func(c *Config) error {
		v := viper.New()

		v.SetConfigFile(c.Paths.Config)
		v.SetConfigType("yaml")

		setupViper(v)

		err := v.ReadInConfig()
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%w: %w", errReadConfig, err)
		}

		if err := v.Unmarshal(c); err != nil {
			return fmt.Errorf("%w: %w", errReadConfig, err)
		}

		autoLock, err := parseDuration(v, "auto_lock", "5m")
		if err != nil {
			return err
		}

		c.AutoLock = autoLock

		clipboardClear, err := parseDuration(v, "clipboard_clear", "30s")
		if err != nil {
			return err
		}

		c.ClipboardClear = clipboardClear

		smartCopy, err := parseDuration(v, "smart_copy", "5s")
		if err != nil {
			return err
		}

		c.SmartCopy = smartCopy

		defaultVault := strings.TrimSpace(v.GetString("default_vault"))
		if defaultVault == "" {
			defaultVault = DefaultVault
		}

		if err := WithVault(defaultVault)(c); err != nil {
			return fmt.Errorf("invalid config default_vault: %w", err)
		}

		c.DefaultVaultName = c.VaultName

		return validateDefaults(c.New)
	}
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

func parseDuration(v *viper.Viper, key, example string) (time.Duration, error) {
	d, err := time.ParseDuration(v.GetString(key))
	if err != nil || d < 0 {
		return 0, fmt.Errorf("%s must be a duration such as %s or 0 to disable", key, example)
	}

	return d, nil
}

func setupViper(v *viper.Viper) {
	v.SetDefault("default_vault", DefaultVault)
	v.SetDefault("icons", true)
	v.SetDefault("search_on_start", false)
	v.SetDefault("privacy_mode", false)
	v.SetDefault("auto_lock", DefaultAutoLock.String())
	v.SetDefault("clipboard_clear", DefaultClipboardClear.String())
	v.SetDefault("smart_copy", DefaultSmartCopy.String())
	v.SetDefault(keyDigits, defaultDigits)
	v.SetDefault(keyPeriod, defaultPeriod)
	v.SetDefault(keyAlgorithm, AlgoSHA1)
	v.SetDefault(keyType, TypeTOTP)
}

func validateDefaults(o *NewOpts) error {
	if o == nil {
		return nil
	}

	if o.Digits < 6 || o.Digits > 8 {
		return fmt.Errorf("invalid config defaults.digits (%d): must be between 6 and 8", o.Digits)
	}

	if o.Period <= 0 {
		return fmt.Errorf("invalid config defaults.period (%d): must be greater than 0", o.Period)
	}

	algo, err := parseAlgorithm(string(o.Algorithm))
	if err != nil {
		return fmt.Errorf("invalid config defaults.algorithm: %w", err)
	}

	o.Algorithm = algo

	t, err := ParseType(string(o.Type))
	if err != nil {
		return fmt.Errorf("invalid config defaults.type: %w", err)
	}

	o.Type = t

	return nil
}
