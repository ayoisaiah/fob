package config

import (
	"github.com/charmbracelet/huh"

	"github.com/ayoisaiah/fob/internal/apperr"
)

var errInputRequired = &apperr.Error{
	Message: "%s is required",
}

func WithInteractiveConfig() Option {
	return func(c *Config) error {
		if c.New.NeedsInteraction() {
			return newInteractiveForm(c)
		}

		return nil
	}
}

func newInteractiveForm(c *Config) error {
	const maxIssuerLength, maxAccountLength = 64, 128

	var basicFields []huh.Field

	if c.New.Issuer == "" {
		basicFields = append(basicFields, huh.NewInput().
			Title("Issuer (e.g: google)").
			CharLimit(maxIssuerLength).
			Validate(func(s string) error {
				if s == "" {
					return errInputRequired.Fmt("Issuer")
				}

				return nil
			}).
			Value(&c.New.Issuer),
		)
	}

	if c.New.Account == "" {
		basicFields = append(basicFields, huh.NewInput().
			Title("Account (e.g: john@example.com)").
			CharLimit(maxAccountLength).
			Value(&c.New.Account),
		)
	}

	if c.New.Secret == "" {
		basicFields = append(basicFields, huh.NewInput().
			Title("Secret Key").
			Validate(func(s string) error {
				if s == "" {
					return errInputRequired.Fmt("Secret Key")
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
