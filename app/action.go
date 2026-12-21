package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/ayoisaiah/fob/internal/account"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
)

const (
	exitNoMatch      = 2
	exitAmbiguous    = 3
	exitCancelled    = 4
	exitUnlockFailed = 5
	exitNoVault      = 6
	exitUsage        = 7
	exitVaultBusy    = 8
	exitInterrupted  = 130
)

var (
	errJSONWithRaw = apperr.WithExitCode(
		exitUsage,
		errors.New("--json and --raw cannot be used together"),
	)
	errClipboardWrite     = errors.New("clipboard unavailable")
	errInvalidMinValidity = apperr.WithExitCode(
		exitUsage,
		errors.New("min-validity must be a non-negative duration"),
	)
)

func errNoVault(vaultName string) error {
	return apperr.WithExitCode(
		exitNoVault,
		fmt.Errorf(
			"vault does not exist yet. Run '%s' to add an authenticator",
			enrollmentCommand(vaultName),
		),
	)
}

func errServiceNotFound(query string) error {
	return apperr.WithExitCode(
		exitNoMatch,
		fmt.Errorf("no matching authenticator found for '%s'", query),
	)
}

func errAmbiguousMatch(query, labels string) error {
	return apperr.WithExitCode(
		exitAmbiguous,
		fmt.Errorf("ambiguous match for '%s': %s (specify issuer:account)", query, labels),
	)
}

var (
	nowFunc   = time.Now
	sleepFunc = func(ctx context.Context, d time.Duration) error {
		timer := time.NewTimer(d)
		defer timer.Stop()

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return nil
		}
	}
)

var writeClipboard = writePlatformClipboard

func newCodeCmd() *cli.Command {
	return &cli.Command{
		Name:      "code",
		Category:  categoryAccounts,
		Usage:     "Generate the current TOTP code for an authenticator",
		ArgsUsage: "<query>",
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    "copy",
				Aliases: []string{"c"},
				Usage:   "Copy the code to the clipboard",
			},
			&cli.BoolFlag{
				Name:    "raw",
				Aliases: []string{"r"},
				Usage:   "Print only the unformatted code",
			},
			newJSONFlag(),
			&cli.BoolFlag{
				Name:    "next",
				Aliases: []string{"n"},
				Usage:   "Generate the next code instead of the current one",
			},
			&cli.DurationFlag{
				Name:  "min-validity",
				Usage: "Wait for the next code if remaining validity is shorter than this duration",
			},
		},
		Action: codeAction,
	}
}

type codeOptions struct {
	minValidity    time.Duration
	raw            bool
	jsonOut        bool
	copyCode       bool
	next           bool
	minValiditySet bool
}

func codeAction(ctx context.Context, cmd *cli.Command) error {
	opts := codeOptions{
		raw:            cmd.Bool("raw"),
		jsonOut:        cmd.Bool("json"),
		copyCode:       cmd.Bool("copy"),
		next:           cmd.Bool("next"),
		minValiditySet: cmd.IsSet("min-validity"),
		minValidity:    cmd.Duration("min-validity"),
	}
	serviceName := strings.TrimSpace(cmd.Args().First())

	if opts.minValidity < 0 {
		return errInvalidMinValidity
	}

	if opts.jsonOut && opts.raw {
		return errJSONWithRaw
	}

	if cmd.Args().Len() != 1 || serviceName == "" {
		return apperr.WithExitCode(
			exitUsage,
			errors.New("expected exactly one account query (e.g. 'fob code github')"),
		)
	}

	return lookupCode(ctx, cmd, serviceName, opts)
}

// defaultAction launches the interactive TUI when invoked with no command.
func defaultAction(_ context.Context, cmd *cli.Command) error {
	if unknown := strings.TrimSpace(cmd.Args().First()); unknown != "" {
		return apperr.WithExitCode(
			exitUsage,
			fmt.Errorf(
				"unknown command %q (use 'fob code %s' to look up a code)",
				unknown,
				unknown,
			),
		)
	}

	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	return tuiAction(cmd, cfg)
}

func lookupCode(
	ctx context.Context,
	cmd *cli.Command,
	serviceName string,
	opts codeOptions,
) error {
	return withVault(cmd, false, func(cfg *config.Config, v *vault.Vault) error {
		minValidity := opts.minValidity
		if !opts.minValiditySet && opts.copyCode && !opts.next {
			minValidity = cfg.MinValidity
		}

		items := v.Find(serviceName)
		if len(items) == 0 {
			return errServiceNotFound(serviceName)
		}

		if (opts.raw || opts.copyCode) && len(items) > 1 {
			return ambiguousMatchError(serviceName, items)
		}

		now := nowFunc()

		var err error
		if !opts.next && minValidity > 0 {
			now, err = waitForMinValidity(ctx, cmd.ErrWriter, items, now, minValidity)
			if err != nil {
				return err
			}
		}

		matches := make([]matchOutput, 0, len(items))

		for i := range items {
			item := &items[i]

			code, err := generateCode(item, now, opts.next)
			if err != nil {
				return err
			}

			out := matchOutput{
				Issuer:  item.Issuer,
				Account: item.Account,
				Type:    string(item.EffectiveType()),
				Label:   item.Label(),
				Code:    code,
			}

			if item.EffectiveType() == account.TypeHOTP {
				out.Counter = item.Counter
				if opts.next {
					out.Counter++
				} else if opts.raw && !opts.copyCode {
					// Advance only on single-match --raw (or --copy below), never on display.
					if _, err := v.IncrementCounter(item.Label()); err != nil {
						return err
					}
				}
			} else {
				out.Period = item.Period
				out.Remaining = otp.RemainingSeconds(item.Period, now)
			}

			matches = append(matches, out)
		}

		if opts.copyCode {
			if err := copyCode(v, &items[0], matches[0].Code, opts.next); err != nil {
				return err
			}

			if cfg.ClipboardClear > 0 {
				if err := scheduleClipboardClear(matches[0].Code, cfg.ClipboardClear); err != nil {
					fmt.Fprintf(
						cmd.ErrWriter,
						"warning: could not schedule clipboard clear: %v\n",
						err,
					)
				}
			}

			if !opts.raw && !opts.jsonOut {
				printCopied(cmd.ErrWriter, matches[0].Label)
				return nil
			}
		}

		if opts.jsonOut {
			return writeJSON(cmd.Writer, matches)
		}

		if opts.raw {
			fmt.Fprintln(cmd.Writer, matches[0].Code)
			return nil
		}

		printMatches(cmd.Writer, matches)

		return nil
	})
}

func copyCode(v *vault.Vault, item *account.Entry, code string, next bool) error {
	if item.IsTimeBased() || next {
		return writeClipboard(code)
	}

	if v == nil {
		return vault.ErrItemNotFound
	}

	label := item.Label()
	if _, err := v.IncrementCounter(label); err != nil {
		return err
	}

	if err := writeClipboard(code); err != nil {
		// Update checks the saved revision so rollback cannot overwrite another writer.
		if _, restoreErr := v.Update(label, *item); restoreErr != nil {
			return fmt.Errorf(
				"clipboard unavailable and HOTP counter could not be restored: %w",
				restoreErr,
			)
		}

		return err
	}

	return nil
}

func waitForMinValidity(
	ctx context.Context,
	errW io.Writer,
	items []account.Entry,
	now time.Time,
	minValidity time.Duration,
) (time.Time, error) {
	// Limit a mixed-period query to one cycle of its longest account.
	var longest time.Duration

	for i := range items {
		if items[i].IsTimeBased() {
			longest = max(longest, time.Duration(items[i].Period)*time.Second)
		}
	}

	deadline := now.Add(longest)

	for {
		var wait time.Duration

		for i := range items {
			delay, err := validityDelay(&items[i], now, minValidity)
			if err != nil {
				return now, err
			}

			wait = max(wait, delay)
		}

		if wait == 0 {
			return now, nil
		}

		if now.Add(wait).After(deadline) {
			return now, errors.New("no shared code window meets min-validity within one rotation")
		}

		if errW != nil {
			fmt.Fprintln(errW, localize.Tf("tui.toast.waiting_next", map[string]any{
				templateSeconds: ceilSeconds(wait),
			}))
		}

		if err := sleepFunc(ctx, wait); err != nil {
			return now, err
		}

		now = nowFunc()
	}
}

func validityDelay(
	item *account.Entry,
	now time.Time,
	minimum time.Duration,
) (time.Duration, error) {
	if minimum <= 0 || !item.IsTimeBased() {
		return 0, nil
	}

	if minimum > time.Duration(item.Period)*time.Second {
		return 0, fmt.Errorf("min-validity (%s) exceeds account period (%ds)", minimum, item.Period)
	}

	if remaining := otp.RemainingDuration(item.Period, now); remaining < minimum {
		return remaining, nil
	}

	return 0, nil
}
