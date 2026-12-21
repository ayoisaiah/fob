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
	flagSearch = &cli.BoolFlag{
		Name:    "search",
		Aliases: []string{"s"},
		Usage:   "Open the TUI with search focused",
	}

	flagPrivacy = &cli.BoolFlag{
		Name:  "privacy",
		Usage: "Hide codes in the TUI until copied or revealed",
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

func newCodeCmd() *cli.Command {
	return &cli.Command{
		Name:      "code",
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

func codeAction(ctx context.Context, cmd *cli.Command) error {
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
		return apperr.WithExitCode(
			exitUsage,
			errors.New("specify an account query (e.g. 'fob code github')"),
		)
	}

	return lookupCode(
		ctx,
		cmd,
		serviceName,
		raw,
		jsonOut,
		copyCode,
		next,
		minValiditySet,
		minValidity,
	)
}

// defaultAction is the default command (e.g. `fob` for TUI or `fob github`).
func defaultAction(ctx context.Context, cmd *cli.Command) error {
	serviceName := strings.TrimSpace(cmd.Args().First())
	if serviceName == "" {
		cfg, err := commandConfig(cmd)
		if err != nil {
			return err
		}

		return tuiAction(cmd, cfg)
	}

	return lookupCode(ctx, cmd, serviceName, false, false, false, false, false, 0)
}

func lookupCode(
	ctx context.Context,
	cmd *cli.Command,
	serviceName string,
	raw, jsonOut, copyCode, next, minValiditySet bool,
	minValidity time.Duration,
) error {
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
				printCopied(cmd.ErrWriter, matches[0].Label)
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
