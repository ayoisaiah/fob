package config

import "github.com/charmbracelet/huh"

func WithInteractiveConfig() Option {
	return func(c *Config) error {
		if c.New.NeedsInteraction() {
			return newInteractiveForm(c)
		}

		return nil
	}
}

func newInteractiveForm(c *Config) error {
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Issuer (e.g: google)").
				CharLimit(64).
				Value(&c.New.Name),

			huh.NewInput().
				Title("Account (e.g: john@example.com)").
				CharLimit(128).
				Value(&c.New.Account),

			huh.NewInput().
				Title("Secret Key").
				EchoMode(huh.EchoModePassword).
				Value(&c.New.Secret),
		),

		// Advanced options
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

			// huh.NewInput().
			// 	Title("Digits"),
			// Value(&c.New.Digits),
		),
	)

	err := form.Run()
	if err != nil {
		return err
	}

	return nil
}
