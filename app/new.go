package app

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"charm.land/huh/v2"
	"github.com/urfave/cli/v3"
	"golang.design/x/clipboard"
	"golang.org/x/term"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

var (
	errEnrollmentCancelled = errors.New("enrollment cancelled")
	errSecretAsArg         = apperr.WithExitCode(
		exitUsage,
		errors.New(
			"passing secrets as command arguments is not allowed; pipe the secret via stdin instead (e.g. 'echo <secret> | fob new github:work')",
		),
	)
	errNewNonInteractive = apperr.WithExitCode(
		exitUsage,
		errors.New(
			"issuer and secret are required in non-interactive mode (e.g. 'echo <secret> | fob new github:work')",
		),
	)
)

func newNewCmd() *cli.Command {
	return &cli.Command{
		Name:      "new",
		Aliases:   []string{"add"},
		Category:  categoryAccounts,
		Usage:     "Add a new TOTP authenticator",
		ArgsUsage: "[<issuer>[:<account>] | <qr-image>]",
		Description: "Examples:\n" +
			"  fob new\n" +
			"  echo <secret> | fob new github:work\n" +
			"  fob new --yes qr.png",
		Flags: append(otpFlags(),
			&cli.BoolFlag{
				Name:  flagForceName,
				Usage: "Overwrite an existing authenticator",
			},
			newYesFlag(),
		),
		Action: newAction,
	}
}

func otpFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:    "algo",
			Aliases: []string{"a"},
			Usage:   "Hashing algorithm (SHA1, SHA256, or SHA512)",
			Config: cli.StringConfig{
				TrimSpace: true,
			},
		},
		&cli.StringFlag{
			Name:    "type",
			Aliases: []string{"t"},
			Usage:   "OTP type (totp, hotp, steam, or yandex)",
			Config: cli.StringConfig{
				TrimSpace: true,
			},
		},
		&cli.Uint64Flag{
			Name:  "counter",
			Usage: "Counter value for HOTP authenticators",
		},
		&cli.StringFlag{
			Name:  "pin",
			Usage: "PIN for Yandex authenticators",
			Config: cli.StringConfig{
				TrimSpace: true,
			},
		},
		&cli.IntFlag{
			Name:    "digits",
			Aliases: []string{"d"},
			Usage:   "Number of digits in the code (6, 7, 8; 5 for steam)",
		},
		&cli.IntFlag{
			Name:    "period",
			Aliases: []string{"p"},
			Usage:   "Time period in seconds between rotations",
		},
	}
}

func newAction(ctx context.Context, cmd *cli.Command) error {
	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	entry, force, confirmPrompt, err := readNewEntry(ctx, cmd, &cfg.Defaults)
	if err != nil {
		return err
	}

	if _, err := config.EnsureConfigFile(cfg.Paths.Config); err != nil {
		return err
	}

	if err := entry.Normalize(); err != nil {
		return err
	}

	if confirmPrompt != "" && !cmd.Bool(flagYesName) {
		detail := fmt.Sprintf("Period: %ds", entry.Period)
		if !entry.IsTimeBased() {
			detail = fmt.Sprintf("Counter: %d", entry.Counter)
		}

		ok, confirmErr := confirm(
			cmd.ErrWriter,
			confirmPrompt,
			fmt.Sprintf(
				"Account: %s\nDigits: %d | %s | Algorithm: %s",
				entry.Label(),
				entry.Digits,
				detail,
				entry.Algorithm,
			),
			"Save",
			apperr.WithExitCode(
				exitUsage,
				errors.New(
					"refusing to save imported authenticator without confirmation in non-interactive mode (use --yes)",
				),
			),
		)
		if confirmErr != nil {
			return confirmErr
		}

		if !ok {
			return apperr.WithExitCode(exitCancelled, errEnrollmentCancelled)
		}
	}

	v, err := openOrCreateVault(cmd, cfg.Paths.Vault, cmd.Bool("password"))
	if err != nil {
		return err
	}
	defer v.Lock()

	if err := v.Add(entry, force); err != nil {
		return err
	}

	item, ok := v.Get(entry.Label())
	if !ok {
		return fmt.Errorf("item '%s' missing immediately after save", entry.Label())
	}

	code, err := item.GenerateAt(nowFunc())
	if err != nil {
		return err
	}

	printSuccess(cmd.ErrWriter, &item, code)

	return nil
}

func applyEnrollmentDefaults(entry, defaults *account.Entry) {
	if account.SchemeFor(entry.EffectiveType()).FixedAlgo == "" {
		entry.Digits = cmp.Or(entry.Digits, defaults.Digits)
		entry.Period = cmp.Or(entry.Period, defaults.Period)
		entry.Algorithm = cmp.Or(entry.Algorithm, defaults.Algorithm)
	}

	entry.ApplyDefaults()
}

func readNewEntry(
	ctx context.Context,
	cmd *cli.Command,
	defaults *account.Entry,
) (entry account.Entry, force bool, confirmPrompt string, err error) {
	force = cmd.Bool("force")

	importedFromFile := false

	if cmd.Args().Len() == 1 {
		path := strings.TrimSpace(cmd.Args().First())
		if info, statErr := os.Stat(path); statErr == nil && !info.IsDir() {
			data, readErr := readBoundedFile(path, maxImportBytes)
			if readErr != nil {
				return account.Entry{}, false, "", readErr
			}
			defer clear(data)

			if otpauth.IsImageData(data) {
				imgEntry, imgErr := otpauth.DecodeQRImage(data)
				if imgErr != nil {
					return account.Entry{}, false, "", imgErr
				}

				entry = *imgEntry

				importedFromFile = true
				confirmPrompt = "Import authenticator from image?"
			}
		}
	}

	// Explicit pre-confirmation trust boundary: when invoked with no arguments,
	// `fob new` silently checks the clipboard for an otpauth:// URI or QR image.
	// Any parsed entry is always shown to the user via confirmPrompt before saving.
	if cmd.Args().Len() == 0 {
		clipEntry, clipErr := otpauth.ReadClipboard(ctx, clipboard.Init)
		if clipErr != nil && !errors.Is(clipErr, otpauth.ErrClipboardEmpty) &&
			!errors.Is(clipErr, otpauth.ErrClipboardInit) {
			return account.Entry{}, false, "", clipErr
		}

		if clipEntry != nil {
			entry = *clipEntry

			confirmPrompt = "Import authenticator from clipboard?"
		}
	}

	if !importedFromFile {
		if rawName := strings.TrimSpace(cmd.Args().First()); rawName != "" {
			if before, after, found := strings.Cut(rawName, ":"); found {
				entry.Issuer = strings.TrimSpace(before)
				entry.Account = strings.TrimSpace(after)
			} else {
				entry.Issuer = rawName
			}
		}
	}

	if err := account.ValidateLabelLength(entry.Issuer, entry.Account); err != nil {
		return account.Entry{}, false, "", err
	}

	if cmd.Args().Len() > 1 {
		return account.Entry{}, false, "", errSecretAsArg
	} else if entry.Secret == "" {
		if cmd.Bool("password-stdin") {
			return account.Entry{}, false, "", apperr.WithExitCode(
				exitUsage,
				errors.New("--password-stdin cannot be used when reading the secret from stdin"),
			)
		}

		if stat, err := os.Stdin.Stat(); err == nil && (stat.Mode()&os.ModeCharDevice) == 0 {
			scanner := bufio.NewScanner(os.Stdin)
			if scanner.Scan() {
				entry.Secret = strings.TrimSpace(scanner.Text())
			}

			if err := scanner.Err(); err != nil {
				return account.Entry{}, false, "", fmt.Errorf("read secret from stdin: %w", err)
			}
		}
	}

	if err := applyOTPFlags(cmd, &entry); err != nil {
		return account.Entry{}, false, "", err
	}

	applyEnrollmentDefaults(&entry, defaults)

	if entry.Issuer == "" || entry.Secret == "" {
		if !isTerminal(os.Stdin) {
			return account.Entry{}, false, "", errNewNonInteractive
		}

		if err := promptNewEntry(&entry); err != nil {
			return account.Entry{}, false, "", err
		}
	}

	return entry, force, confirmPrompt, nil
}

func applyOTPFlags(cmd *cli.Command, entry *account.Entry) error {
	if cmd.IsSet("type") {
		entryType, err := account.ParseType(cmd.String("type"))
		if err != nil {
			return err
		}

		if entryType != entry.EffectiveType() && (entry.Type != "" || entry.Digits != 0) {
			*entry = entryForType(entry, entryType)
		}

		entry.Type = entryType
	}

	if cmd.IsSet("counter") {
		if entry.EffectiveType() != account.TypeHOTP {
			return errors.New("--counter requires HOTP")
		}

		entry.Counter = cmd.Uint64("counter")
	}

	if cmd.IsSet("pin") {
		if !account.SchemeFor(entry.Type).NeedsPIN {
			return errors.New("--pin requires Yandex")
		}

		entry.PIN = cmd.String("pin")
	}

	if cmd.IsSet("digits") {
		entry.Digits = cmd.Int("digits")
		if entry.Digits <= 0 {
			return errors.New("digits must be positive")
		}
	}

	if cmd.IsSet("period") {
		if !entry.IsTimeBased() {
			return errors.New("HOTP has no period")
		}

		entry.Period = cmd.Int("period")
		if entry.Period <= 0 {
			return errors.New("period must be positive")
		}
	}

	if cmd.IsSet("algo") {
		algo, err := account.ParseAlgorithm(cmd.String("algo"))
		if err != nil {
			return err
		}

		if account.SchemeFor(entry.EffectiveType()).FixedAlgo != "" {
			return errors.New("--algo requires HOTP or TOTP")
		}

		entry.Algorithm = algo
	}

	return nil
}

func promptNewEntry(entry *account.Entry) error {
	var fields []huh.Field

	if entry.Issuer == "" {
		fields = append(fields, huh.NewInput().
			Title("Issuer (e.g: google)").
			Validate(func(s string) error {
				if s == "" {
					return errors.New("Issuer is required")
				}

				return account.ValidateLabelLength(s, "")
			}).
			Value(&entry.Issuer),
		)
	}

	if entry.Account == "" {
		fields = append(fields, huh.NewInput().
			Title("Account (e.g: john@example.com)").
			Validate(func(s string) error { return account.ValidateLabelLength("", s) }).
			Value(&entry.Account),
		)
	}

	if entry.Secret == "" {
		fields = append(fields, huh.NewInput().
			Title("Secret Key").
			Validate(func(s string) error {
				if s == "" {
					return errors.New("Secret Key is required")
				}

				return nil
			}).
			EchoMode(huh.EchoModePassword).
			Value(&entry.Secret),
		)
	}

	return huh.NewForm(huh.NewGroup(fields...)).WithTheme(huhTheme()).Run()
}

func isTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}
