package app

import (
	"bufio"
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
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

var errEnrollmentCancelled = errors.New("enrollment cancelled")

var newCmd = cli.Command{
	Name:    "new",
	Aliases: []string{"n"},
	Usage:   localize.T("new.usage"),
	Flags: []cli.Flag{
		flagAlgo,
		flagDigits,
		flagForce,
		flagPeriod,
	},
	Action: newAction,
}

var (
	flagDigits = &cli.IntFlag{
		Name:    "digits",
		Aliases: []string{"d"},
		Usage:   "Number of digits in the code (6, 7, 8)",
	}

	flagPeriod = &cli.IntFlag{
		Name:    "period",
		Aliases: []string{"p"},
		Usage:   "Time period in seconds between rotations",
	}

	flagAlgo = &cli.StringFlag{
		Name:    "algo",
		Aliases: []string{"a"},
		Usage:   "Hashing algorithm (SHA1, SHA256, or SHA512)",
		Config: cli.StringConfig{
			TrimSpace: true,
		},
	}

	flagForce = &cli.BoolFlag{
		Name:    flagForceName,
		Aliases: []string{"f"},
		Usage:   "Overwrite an existing authenticator",
	}
)

func newAction(ctx context.Context, cmd *cli.Command) error {
	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	entry, force, importedFromClipboard, err := readNewEntry(ctx, cmd, &cfg.Defaults)
	if err != nil {
		return err
	}

	if _, err := config.EnsureConfigFile(cfg.Paths.Config); err != nil {
		return err
	}

	if err := entry.Normalize(); err != nil {
		return err
	}

	if importedFromClipboard && isTerminal(os.Stdin) {
		ok, confirmErr := confirmImportedAccount(&entry)
		if confirmErr != nil {
			return confirmErr
		}

		if !ok {
			return errEnrollmentCancelled
		}
	}

	v, err := openOrCreateVault(cmd, cfg.Paths.Vault)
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

	code, err := otp.GenerateTOTP(
		item.Secret,
		item.Period,
		item.Digits,
		item.Algorithm.HashFunc(),
	)
	if err != nil {
		return err
	}

	printSuccess(cmd.Writer, &item, code)

	return nil
}

func readNewEntry(
	ctx context.Context,
	cmd *cli.Command,
	defaults *account.Entry,
) (entry account.Entry, force, importedFromClipboard bool, err error) {
	entry = *defaults
	force = cmd.Bool("force")

	if cmd.Args().Len() == 0 {
		clipEntry, clipErr := otpauth.ReadClipboard(ctx, clipboard.Init)
		if clipErr != nil && !errors.Is(clipErr, otpauth.ErrClipboardEmpty) &&
			!errors.Is(clipErr, otpauth.ErrClipboardInit) {
			return account.Entry{}, false, false, clipErr
		}

		if clipEntry != nil {
			importedFromClipboard = true

			if clipEntry.Issuer != "" {
				entry.Issuer = clipEntry.Issuer
			}

			if clipEntry.Account != "" {
				entry.Account = clipEntry.Account
			}

			if clipEntry.Secret != "" {
				entry.Secret = clipEntry.Secret
			}

			if clipEntry.Digits != 0 {
				entry.Digits = clipEntry.Digits
			}

			if clipEntry.Period != 0 {
				entry.Period = clipEntry.Period
			}

			if clipEntry.Algorithm != "" {
				entry.Algorithm = clipEntry.Algorithm
			}
		}
	}

	if rawName := strings.TrimSpace(cmd.Args().First()); rawName != "" {
		if before, after, found := strings.Cut(rawName, ":"); found {
			entry.Issuer = strings.TrimSpace(before)
			entry.Account = strings.TrimSpace(after)
		} else {
			entry.Issuer = rawName
		}
	}

	if err := account.ValidateLabelLength(entry.Issuer, entry.Account); err != nil {
		return account.Entry{}, false, false, err
	}

	if cmd.Args().Len() > 1 {
		entry.Secret = cmd.Args().Get(1)
	} else if entry.Secret == "" {
		if stat, err := os.Stdin.Stat(); err == nil && (stat.Mode()&os.ModeCharDevice) == 0 {
			scanner := bufio.NewScanner(os.Stdin)
			if scanner.Scan() {
				entry.Secret = strings.TrimSpace(scanner.Text())
			}
		}
	}

	if cmd.IsSet("digits") {
		entry.Digits = cmd.Int("digits")
	}

	if cmd.IsSet("period") {
		entry.Period = cmd.Int("period")
	}

	if cmd.IsSet("algo") {
		algo, err := account.ParseAlgorithm(cmd.String("algo"))
		if err != nil {
			return account.Entry{}, false, false, err
		}

		entry.Algorithm = algo
	}

	if entry.Issuer == "" || entry.Secret == "" {
		if err := promptNewEntry(&entry); err != nil {
			return account.Entry{}, false, false, err
		}
	}

	return entry, force, importedFromClipboard, nil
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

	return huh.NewForm(huh.NewGroup(fields...)).Run()
}

func isTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

func confirmImportedAccount(o *account.Entry) (bool, error) {
	confirmed := true

	summary := fmt.Sprintf(
		"Account: %s\nDigits: %d | Period: %ds | Algorithm: %s",
		o.Label(),
		o.Digits,
		o.Period,
		o.Algorithm,
	)

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewConfirm().
				Title("Import authenticator from clipboard?").
				Description(summary).
				Affirmative("Save").
				Negative("Cancel").
				Value(&confirmed),
		),
	)

	if err := form.Run(); err != nil {
		return false, err
	}

	return confirmed, nil
}
