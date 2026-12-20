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
	exitNoMatch   = 2
	exitAmbiguous = 3
)

var (
	errFlagNeedsQuery = errors.New(
		"specify an account when using --raw, --copy, --next, --min-validity, or --json",
	)
	errJSONWithRaw        = errors.New("--json and --raw cannot be used together")
	errClipboardWrite     = errors.New("clipboard unavailable")
	errInvalidMinValidity = errors.New("min-validity must be a non-negative duration")
)

func errNoVault(vaultName string) error {
	return fmt.Errorf(
		"vault does not exist yet. Run '%s' to add an authenticator",
		enrollmentCommand(vaultName),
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
	flagCopy = &cli.BoolFlag{
		Name:    "copy",
		Aliases: []string{"c"},
		Usage:   localize.T("flag.copy.usage"),
	}

	flagRaw = &cli.BoolFlag{
		Name:    "raw",
		Aliases: []string{"r"},
		Usage:   localize.T("flag.raw.usage"),
	}

	flagNext = &cli.BoolFlag{
		Name:    "next",
		Aliases: []string{"n"},
		Usage:   localize.T("flag.next.usage"),
	}

	flagMinValidity = &cli.DurationFlag{
		Name:  "min-validity",
		Usage: localize.T("flag.min_validity.usage"),
	}

	flagSearch = &cli.BoolFlag{
		Name:    "search",
		Aliases: []string{"s"},
		Usage:   localize.T("flag.search.usage"),
	}

	flagPrivacy = &cli.BoolFlag{
		Name:  "privacy",
		Usage: localize.T("flag.privacy.usage"),
	}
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

// defaultAction is the default command (e.g. `fob` for TUI or `fob github`).
func defaultAction(ctx context.Context, cmd *cli.Command) error {
	raw := cmd.Bool("raw")
	jsonOut := cmd.Bool("json")
	copyCode := cmd.Bool("copy")
	next := cmd.Bool("next")
	minValiditySet := cmd.IsSet("min-validity")
	minValidity := cmd.Duration("min-validity")
	serviceName := strings.TrimSpace(cmd.Args().First())

	if minValidity < 0 {
		return errInvalidMinValidity
	}

	if jsonOut && raw {
		return errJSONWithRaw
	}

	if serviceName == "" {
		if raw || copyCode || next || minValiditySet || jsonOut {
			return errFlagNeedsQuery
		}

		cfg, err := commandConfig(cmd)
		if err != nil {
			return err
		}

		return tuiAction(cmd, cfg)
	}

	return withVault(cmd, false, func(cfg *config.Config, v *vault.Vault) error {
		if !minValiditySet && copyCode && !next {
			minValidity = cfg.MinValidity
		}

		items := v.Find(serviceName)
		if len(items) == 0 {
			return errServiceNotFound(serviceName)
		}

		if (raw || copyCode) && len(items) > 1 {
			return ambiguousMatchError(serviceName, items)
		}

		now := nowFunc()

		var err error
		if !next && minValidity > 0 {
			now, err = waitForMinValidity(ctx, cmd.ErrWriter, items, now, minValidity)
			if err != nil {
				return err
			}
		}

		matches := make([]matchOutput, 0, len(items))

		for i := range items {
			item := &items[i]

			code, err := generateCode(item, now, next)
			if err != nil {
				return err
			}

			matches = append(matches, matchOutput{
				Issuer:    item.Issuer,
				Account:   item.Account,
				Label:     item.Label(),
				Code:      code,
				Period:    item.Period,
				Remaining: otp.RemainingSeconds(item.Period, now),
			})
		}

		if copyCode {
			if err := writeClipboard(matches[0].Code); err != nil {
				return err
			}

			if !raw && !jsonOut {
				printCopied(cmd.Writer, matches[0].Label)
				return nil
			}
		}

		if jsonOut {
			if len(matches) == 1 {
				return writeJSON(cmd.Writer, matches[0])
			}

			return writeJSON(cmd.Writer, matches)
		}

		if raw {
			fmt.Fprintln(cmd.Writer, matches[0].Code)
			return nil
		}

		printMatches(cmd.Writer, matches)

		return nil
	})
}

func waitForMinValidity(
	ctx context.Context,
	errW io.Writer,
	items []account.Entry,
	now time.Time,
	minValidity time.Duration,
) (time.Time, error) {
	var wait time.Duration

	for i := range items {
		item := &items[i]

		period := time.Duration(item.Period) * time.Second
		if minValidity > period {
			return now, fmt.Errorf(
				"min-validity (%s) exceeds account period (%ds)",
				minValidity,
				item.Period,
			)
		}

		rem := otp.RemainingDuration(item.Period, now)
		if rem < minValidity && rem > wait {
			wait = rem
		}
	}

	if wait <= 0 {
		return now, nil
	}

	if errW != nil {
		secs := int(max(1, (wait+time.Second-1)/time.Second))
		fmt.Fprintln(errW, localize.Tf("tui.toast.waiting_next", map[string]any{
			templateSeconds: secs,
		}))
	}

	if err := sleepFunc(ctx, wait); err != nil {
		return now, err
	}

	return nowFunc(), nil
}
