package app

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"

	"charm.land/huh/v2"
	"github.com/urfave/cli/v3"
	"golang.design/x/clipboard"
	"golang.org/x/term"

	"github.com/ayoisaiah/fob/internal/account"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/otpauth"
)

func newNewCmd() *cli.Command {
	return &cli.Command{
		Name:      "new",
		Aliases:   []string{"add"},
		Category:  categoryAccounts,
		Usage:     "Add a new OTP authenticator",
		ArgsUsage: "[<issuer>[:<account>]]",
		Description: "Examples:\n" +
			"  fob new\n" +
			"  echo <secret> | fob new github:work\n" +
			"  fob new --yes --qr qr.png",
		Flags: append(otpFlags(),
			&cli.StringFlag{
				Name:  "qr",
				Usage: "Read authenticator from a QR code image file",
				Config: cli.StringConfig{
					TrimSpace: true,
				},
			},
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

// newAction runs `fob new`, reading, completing, confirming, saving, and outputting the new OTP entry.
func newAction(ctx context.Context, cmd *cli.Command) error {
	cfg, err := resolveConfig(cmd)
	if err != nil {
		return err
	}

	if cmd.Args().Len() > 1 {
		return errNewTooManyArgs
	}

	// Read and confirm the entry before opening or creating the vault so bad
	// input or a cancelled prompt never creates an empty vault, prompts for a
	// password unnecessarily, or holds the vault lock during user input.
	entry, confirmPrompt, err := readEntrySource(ctx, cmd)
	if err != nil {
		return err
	}

	if err := completeNewEntry(cmd, &entry, &cfg.Defaults); err != nil {
		return err
	}

	if entry.EffectiveType() == account.TypeHOTP && entry.Counter == math.MaxUint64 {
		return errInvalidHOTPCounter
	}

	if err := confirmNewEntry(cmd, &entry, confirmPrompt); err != nil {
		return err
	}

	code, err := saveNewEntry(ctx, cmd, cfg, &entry)
	if err != nil {
		return err
	}

	copyErr := writeClipboard(code)
	printSuccess(cmd, &entry, copyErr == nil)

	if copyErr != nil {
		fmt.Fprintf(cmd.ErrWriter, "warning: could not copy code to clipboard: %v\n", copyErr)
	} else if cfg.ClipboardClear > 0 {
		scheduleClearOrWarn(cmd.ErrWriter, code, cfg.ClipboardClear)
	}

	return printCode(cmd, code)
}

// applyConfiguredDefaults fills unset digits, period, and algorithm fields from
// config defaults for schemes that do not enforce a fixed algorithm.
func applyConfiguredDefaults(entry, defaults *account.Entry) {
	if account.SchemeFor(entry.EffectiveType()).FixedAlgo != "" {
		return
	}

	entry.Digits = cmp.Or(entry.Digits, defaults.Digits)
	entry.Period = cmp.Or(entry.Period, defaults.Period)
	entry.Algorithm = cmp.Or(entry.Algorithm, defaults.Algorithm)
}

// readEntrySource loads an initial entry from --qr or, when invoked with no
// arguments, from an otpauth:// URI or QR image on the clipboard.
// It returns a confirmation prompt when an external source provided the entry.
func readEntrySource(
	ctx context.Context,
	cmd *cli.Command,
) (account.Entry, string, error) {
	if cmd.IsSet("qr") {
		path := cmd.String("qr")
		if path == "" {
			return account.Entry{}, "", errQRPathRequired
		}

		entry, err := readQRImageFile(path)
		if err != nil {
			return account.Entry{}, "", err
		}

		return entry, "Import authenticator from image?", nil
	}

	if cmd.Args().Len() != 0 {
		return account.Entry{}, "", nil
	}

	// Explicit pre-confirmation trust boundary: when invoked with no arguments,
	// `fob new` silently checks the clipboard for an otpauth:// URI or QR image.
	// Any parsed entry is always shown to the user via confirmPrompt before saving.
	entry, err := otpauth.ReadClipboard(ctx, clipboard.Init)
	if errors.Is(err, otpauth.ErrClipboardEmpty) ||
		errors.Is(err, otpauth.ErrClipboardInit) {
		return account.Entry{}, "", nil
	}

	if err != nil {
		return account.Entry{}, "", err
	}

	if entry == nil {
		return account.Entry{}, "", nil
	}

	return *entry, "Import authenticator from clipboard?", nil
}

// completeNewEntry fills entry from positional args, stdin, flags, defaults,
// and interactive prompts as needed, then normalizes and validates it.
func completeNewEntry(
	cmd *cli.Command,
	entry, defaults *account.Entry,
) error {
	// Positional issuer[:account] overrides the label from --qr/clipboard
	if arg := strings.TrimSpace(cmd.Args().First()); arg != "" {
		issuer, acct, found := strings.Cut(arg, ":")

		entry.Issuer = strings.TrimSpace(issuer)
		if found {
			entry.Account = strings.TrimSpace(acct)
		}
	}

	if err := account.ValidateLabelLength(entry.Issuer, entry.Account); err != nil {
		return err
	}

	if entry.Secret == "" {
		secret, err := readSecretFromStdin(cmd)
		if err != nil {
			return err
		}

		entry.Secret = secret
	}

	if err := applyOTPFlags(cmd, entry); err != nil {
		return err
	}

	applyConfiguredDefaults(entry, defaults)

	if entry.Issuer == "" || entry.Secret == "" {
		if !isTerminal(os.Stdin) {
			return errNewNonInteractive
		}

		if err := promptNewEntry(entry); err != nil {
			return err
		}
	}

	return entry.Normalize()
}

// confirmNewEntry asks the user to confirm saving an entry from an external
// source unless prompt is empty or --yes is set.
func confirmNewEntry(
	cmd *cli.Command,
	entry *account.Entry,
	prompt string,
) error {
	if prompt == "" || cmd.Bool(flagYesName) {
		return nil
	}

	detail := fmt.Sprintf("Period: %ds", entry.Period)
	if !entry.IsTimeBased() {
		detail = fmt.Sprintf("Counter: %d", entry.Counter)
	}

	ok, err := confirm(
		cmd.ErrWriter,
		prompt,
		fmt.Sprintf(
			"Account: %s\nDigits: %d | %s | Algorithm: %s",
			entry.Label(),
			entry.Digits,
			detail,
			entry.Algorithm,
		),
		"Save",
		errSaveImportNonInteractive,
	)
	if err != nil {
		return err
	}

	if !ok {
		return errEnrollmentCancelled
	}

	return nil
}

// saveNewEntry opens or creates the vault, generates the enrollment code
// (waiting for MinValidity on time-based entries), advances the HOTP counter,
// and saves entry.
func saveNewEntry(
	ctx context.Context,
	cmd *cli.Command,
	cfg *config.Config,
	entry *account.Entry,
) (string, error) {
	v, err := openOrCreateVault(cmd, cfg.Paths.Vault, cmd.Bool("password"))
	if err != nil {
		return "", err
	}

	defer v.Lock()

	now := nowFunc()
	if entry.IsTimeBased() && cfg.MinValidity > 0 {
		now, err = waitForMinValidity(
			ctx,
			cmd.ErrWriter,
			[]account.Entry{*entry},
			now,
			cfg.MinValidity,
		)
		if err != nil {
			return "", err
		}
	}

	code, err := entry.GenerateAt(now)
	if err != nil {
		return "", err
	}

	// Enrollment delivers the current code on stdout even if copying fails.
	if entry.EffectiveType() == account.TypeHOTP {
		entry.Counter++
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	if err := v.Add(*entry, cmd.Bool(flagForceName)); err != nil {
		return "", err
	}

	return code, nil
}

// readQRImageFile reads a bounded image file from path and decodes its OTP QR payload.
func readQRImageFile(path string) (account.Entry, error) {
	data, err := readBoundedFile(path, maxImportBytes)
	if err != nil {
		return account.Entry{}, err
	}
	defer clear(data)

	if !otpauth.IsImageData(data) {
		return account.Entry{}, fmt.Errorf("%s is not a supported image file", path)
	}

	entry, err := otpauth.DecodeQRImage(data)
	if err != nil {
		return account.Entry{}, err
	}

	return *entry, nil
}

// readSecretFromStdin reads a single secret line when stdin is not a terminal.
func readSecretFromStdin(cmd *cli.Command) (string, error) {
	if cmd.Bool("password-stdin") {
		return "", errNewPassStdin
	}

	if stat, err := os.Stdin.Stat(); err == nil &&
		(stat.Mode()&os.ModeCharDevice) == 0 {
		scanner := bufio.NewScanner(os.Stdin)
		if scanner.Scan() {
			return strings.TrimSpace(scanner.Text()), nil
		}

		if err := scanner.Err(); err != nil {
			return "", fmt.Errorf("read secret from stdin: %w", err)
		}
	}

	return "", nil
}

// applyOTPFlags validates and applies CLI OTP flags to entry.
func applyOTPFlags(cmd *cli.Command, entry *account.Entry) error {
	if cmd.IsSet("type") {
		entryType, err := account.ParseType(cmd.String("type"))
		if err != nil {
			return wrapExitCode(exitUsage, err)
		}

		if entryType != entry.EffectiveType() &&
			(entry.Type != "" || entry.Digits != 0) {
			*entry = entryForType(entry, entryType)
		}

		entry.Type = entryType
	}

	if cmd.IsSet("counter") {
		if entry.EffectiveType() != account.TypeHOTP {
			return errCounterNeedsHOTP
		}

		entry.Counter = cmd.Uint64("counter")
	}

	if cmd.IsSet("pin") {
		if !account.SchemeFor(entry.Type).NeedsPIN {
			return errPINNeedsYandex
		}

		entry.PIN = cmd.String("pin")
	}

	if cmd.IsSet("digits") {
		entry.Digits = cmd.Int("digits")
		if entry.Digits <= 0 {
			return errDigitsPositive
		}
	}

	if cmd.IsSet("period") {
		if !entry.IsTimeBased() {
			return errHOTPNoPeriod
		}

		entry.Period = cmd.Int("period")
		if entry.Period <= 0 {
			return errPeriodPositive
		}
	}

	if cmd.IsSet("algo") {
		algo, err := account.ParseAlgorithm(cmd.String("algo"))
		if err != nil {
			return wrapExitCode(exitUsage, err)
		}

		if account.SchemeFor(entry.EffectiveType()).FixedAlgo != "" {
			return errAlgoNeedsHOTP
		}

		entry.Algorithm = algo
	}

	return nil
}

// promptNewEntry interactively prompts for any missing issuer, account, or secret fields.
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
