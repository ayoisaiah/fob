package config

import (
	"errors"

	"charm.land/huh/v2"
)

func WithInteractiveConfig() Option {
	return func(c *Config) error {
		if c.New.NeedsInteraction() {
			return newInteractiveForm(c)
		}

		return nil
	}
}

func newInteractiveForm(c *Config) error {
	var basicFields []huh.Field

	if c.New.Issuer == "" {
		basicFields = append(basicFields, huh.NewInput().
			Title("Issuer (e.g: google)").
			Validate(func(s string) error {
				if s == "" {
					return errors.New("Issuer is required")
				}

				return ValidateLabelLength(s, "")
			}).
			Value(&c.New.Issuer),
		)
	}

	if c.New.Account == "" {
		basicFields = append(basicFields, huh.NewInput().
			Title("Account (e.g: john@example.com)").
			Validate(func(s string) error { return ValidateLabelLength("", s) }).
			Value(&c.New.Account),
		)
	}

	if c.New.Secret == "" {
		basicFields = append(basicFields, huh.NewInput().
			Title("Secret Key").
			Validate(func(s string) error {
				if s == "" {
					return errors.New("Secret Key is required")
				}

				return nil
			}).
			EchoMode(huh.EchoModePassword).
			Value(&c.New.Secret),
		)
	}

	form := huh.NewForm(huh.NewGroup(basicFields...))

	if err := form.Run(); err != nil {
		return err
	}

	return nil
}
