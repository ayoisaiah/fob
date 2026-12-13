package config

import (
	"errors"
	"fmt"
	"os"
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
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return errReadConfig.Wrap(err)
			}

			if writeErr := v.WriteConfig(); writeErr != nil {
				return errWriteConfig.Wrap(writeErr)
			}
		}

		if err := v.Unmarshal(c); err != nil {
			return errReadConfig.Wrap(err)
		}

		timeout, err := time.ParseDuration(v.GetString("auto_lock"))
		if err != nil || timeout < 0 {
			return errors.New("auto_lock must be a duration such as 5m or 0 to disable")
		}

		c.AutoLock = timeout

		return validateDefaults(c.New)
	}
}

func setupViper(v *viper.Viper) {
	v.SetDefault("icons", true)
	v.SetDefault("auto_lock", DefaultAutoLock.String())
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
