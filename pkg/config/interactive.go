package config

import (
	"strconv"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/charmbracelet/huh"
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
	var showAdvancedOpts bool

	var basicFields []huh.Field

	if c.New.Issuer == "" {
		basicFields = append(basicFields, huh.NewInput().
			Title("Issuer (e.g: google)").
			CharLimit(64).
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
			CharLimit(128).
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

	basicFields = append(basicFields, huh.NewConfirm().
		Title("Configure advanced settings?").
		Description("Algorithm, Type, Digits, Period").
		Affirmative("Yes").
		Negative("No").
		Value(&showAdvancedOpts),
	)

	basicForm := huh.NewForm(huh.NewGroup(basicFields...))

	digits, period := strconv.Itoa(c.New.Digits), strconv.Itoa(c.New.Period)

	advancedForm := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[OTPType]().
				Title("Type").
				Options(
					huh.NewOption[OTPType]("Time-based (TOTP)", "totp"),
					huh.NewOption[OTPType]("Counter-based (HOTP)", "hotp"),
					huh.NewOption[OTPType]("Mobile-OTP (mOTP)", "mOTP"),
					huh.NewOption[OTPType]("Steam", "steam"),
					huh.NewOption[OTPType]("Yandex", "yandex"),
				).
				Value(&c.New.Type),

			huh.NewSelect[Algorithm]().
				Title("Algorithm").
				Options(
					huh.NewOption[Algorithm]("SHA1 (default)", "sha1"),
					huh.NewOption[Algorithm]("SHA256", "sha256"),
					huh.NewOption[Algorithm]("SHA512", "sha512"),
				).
				Value(&c.New.Algorithm),

			huh.NewInput().
				Title("Digits").
				Value(&digits).
				Validate(func(s string) error {
					n, err := strconv.Atoi(s)
					c.New.Digits = n

					return err
				}),

			huh.NewInput().
				Title("Period").
				Value(&period).
				Validate(func(s string) error {
					n, err := strconv.Atoi(s)
					c.New.Period = n

					return err
				}),
		),
	)

	if err := basicForm.Run(); err != nil {
		return err
	}

	if showAdvancedOpts {
		if err := advancedForm.Run(); err != nil {
			return err
		}
	}

	return nil
}
