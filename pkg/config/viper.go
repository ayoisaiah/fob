package config

import (
	"errors"
	"os"

	"github.com/spf13/viper"
)

const (
	keyDigits    = "defaults.digits"
	keyAlgorithm = "defaults.algorithm"
	keyPeriod    = "defaults.period"
	keyCounter   = "defaults.counter"
)

// WithViperConfig returns an Option that loads configuration from Viper.
func WithViperConfig() Option {
	return func(c *Config) error {
		v := viper.New()

		v.SetConfigFile(c.Paths.Config)
		v.SetConfigType("yaml")

		setupViper(v, c)

		err := v.ReadInConfig()
		if err == nil {
			return loadViperConfig(v, c)
		}

		if !errors.Is(err, os.ErrNotExist) {
			return errReadConfig.Wrap(err)
		}

		if err := v.WriteConfig(); err != nil {
			return errWriteConfig.Wrap(err)
		}

		return loadViperConfig(v, c)
	}
}

// setupViper configures Viper with defaults and prompt values.
func setupViper(v *viper.Viper, c *Config) {
	// Set defaults
	v.SetDefault(keyDigits, 6)
	v.SetDefault(keyPeriod, 30)
	v.SetDefault(keyAlgorithm, "SHA1")
	v.SetDefault(keyCounter, 0)
}

// loadViperConfig loads configuration from Viper into the Config struct.
func loadViperConfig(v *viper.Viper, c *Config) error {
	return v.Unmarshal(c)
}
