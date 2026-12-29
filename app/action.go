package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/ayoisaiah/fob/internal/account"

	"github.com/urfave/cli/v3"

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
		Usage:     "Generate the current OTP code for an authenticator",
		ArgsUsage: argsUsageQuery,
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

// codeAction parses options for `fob code` and delegates to lookupCode.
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
		return errCodeUsage
	}

	return lookupCode(ctx, cmd, serviceName, opts)
}

// defaultAction launches the interactive TUI when invoked with no command.
func defaultAction(_ context.Context, cmd *cli.Command) error {
	if unknown := strings.TrimSpace(cmd.Args().First()); unknown != "" {
		return errUnknownRootCmd.Fmt(unknown, unknown)
	}

	cfg, err := resolveConfig(cmd)
	if err != nil {
		return err
	}

	return tuiAction(cmd, cfg)
}

// lookupCode finds matching accounts, optionally waits for MinValidity,
// generates codes, advances HOTP counters when requested, and outputs or copies the result.
func lookupCode(
	ctx context.Context,
	cmd *cli.Command,
	serviceName string,
	opts codeOptions,
) error {
	return withVault(cmd, vaultOptions{}, func(cfg *config.Config, v *vault.Vault) error {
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

				rem := otp.RemainingSeconds(item.Period, now)
				if opts.next {
					out.StartsIn = rem
					out.Remaining = rem + item.Period
				} else {
					out.Remaining = rem
				}
			}

			matches = append(matches, out)
		}

		if opts.copyCode {
			if err := copyCode(v, &items[0], matches[0].Code, opts.next); err != nil {
				return err
			}

			if cfg.ClipboardClear > 0 {
				scheduleClearOrWarn(cmd.ErrWriter, matches[0].Code, cfg.ClipboardClear)
			}

			if !opts.raw && !opts.jsonOut {
				printCopied(cmd, matches[0].Label)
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

		printMatches(cmd, matches)

		return nil
	})
}

// copyCode copies code to the clipboard, advancing the HOTP counter for
// non-preview copies and restoring it if copying fails.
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

// waitForMinValidity sleeps until all time-based items have at least
// minValidity remaining, bounded to one cycle of the longest period.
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

	errFile, ok := errW.(*os.File)
	isTTY := ok && isTerminal(errFile)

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

		if err := sleepWithCountdown(ctx, errW, wait, isTTY); err != nil {
			return now, err
		}

		now = nowFunc()
	}
}

// sleepWithCountdown sleeps for wait, updating a live countdown on TTY stderr
// and clearing the line on return or cancellation.
func sleepWithCountdown(
	ctx context.Context,
	errW io.Writer,
	wait time.Duration,
	isTTY bool,
) error {
	if !isTTY || errW == nil {
		if errW != nil {
			fmt.Fprintln(errW, waitingNextMessage(wait))
		}

		return sleepFunc(ctx, wait)
	}

	defer fmt.Fprint(errW, "\r\033[K")

	deadline := nowFunc().Add(wait)
	for remaining := wait; remaining > 0; remaining = deadline.Sub(nowFunc()) {
		fmt.Fprintf(errW, "\r\033[K%s", waitingNextMessage(remaining))

		// Re-read the clock so slow terminal writes don't overshoot the deadline.
		step := min(deadline.Sub(nowFunc()), time.Second)
		if step <= 0 {
			break
		}

		if err := sleepFunc(ctx, step); err != nil {
			return err
		}
	}

	return nil
}

// waitingNextMessage formats the localized countdown message for wait.
func waitingNextMessage(wait time.Duration) string {
	return localize.Tf("tui.toast.waiting_next", map[string]any{
		templateSeconds: ceilSeconds(wait),
	})
}

// validityDelay returns how long item must wait to reach minimum remaining
// validity, or an error if minimum exceeds the item's period.
func validityDelay(
	item *account.Entry,
	now time.Time,
	minimum time.Duration,
) (time.Duration, error) {
	if minimum <= 0 || !item.IsTimeBased() {
		return 0, nil
	}

	if minimum > time.Duration(item.Period)*time.Second {
		return 0, errMinValidityExceeds.Fmt(minimum, item.Period)
	}

	if remaining := otp.RemainingDuration(item.Period, now); remaining < minimum {
		return remaining, nil
	}

	return 0, nil
}
