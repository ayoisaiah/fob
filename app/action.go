package app

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/nicksnyder/go-i18n/v2/i18n"
	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/report"
)

const (
	exitNoMatch   = 2
	exitAmbiguous = 3
)

var (
	errServiceNotFound = &apperr.Error{
		Message:  "no matching authenticator found for '%s'",
		ExitCode: exitNoMatch,
	}
	errNoVault = &apperr.Error{
		Message: "vault does not exist yet. Run '%s' to add an authenticator",
	}
	errFlagNeedsQuery = &apperr.Error{
		Message: "specify an account when using --raw, --copy, --next, or --min-validity",
	}
	errAmbiguousMatch = &apperr.Error{
		Message:  "ambiguous match for '%s': %s (specify issuer:account)",
		ExitCode: exitAmbiguous,
	}
	errClipboardWrite     = &apperr.Error{Message: "clipboard unavailable"}
	errInvalidMinValidity = &apperr.Error{
		Message: "min-validity must be a non-negative duration",
	}
	errMinValidityExceedsPeriod = &apperr.Error{
		Message: "min-validity (%s) exceeds account period (%ds)",
	}
)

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
	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	raw := cmd.Bool("raw")
	copyCode := cmd.Bool("copy")
	next := cmd.Bool("next")
	minValiditySet := cmd.IsSet("min-validity")
	minValidity := cmd.Duration("min-validity")
	serviceName := strings.TrimSpace(cmd.Args().First())

	if minValidity < 0 {
		return errInvalidMinValidity
	}

	if serviceName == "" {
		if raw || copyCode || next || minValiditySet {
			return errFlagNeedsQuery
		}

		return tuiAction(ctx, cmd)
	}

	if !minValiditySet && copyCode && !next {
		minValidity = cfg.SmartCopy
	}

	if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault.Fmt(enrollmentCommand(cfg.VaultName))
	}

	v, err := openVault(cmd, cfg.Paths.Vault)
	if err != nil {
		return err
	}

	items := v.Find(serviceName)
	if len(items) == 0 {
		return errServiceNotFound.Fmt(serviceName)
	}

	if (raw || copyCode) && len(items) > 1 {
		return ambiguousMatchError(serviceName, items)
	}

	now := nowFunc()

	if !next && minValidity > 0 {
		now, err = waitForMinValidity(ctx, cmd.ErrWriter, items, now, minValidity)
		if err != nil {
			return err
		}
	}

	matches := make([]report.MatchOutput, 0, len(items))

	for i := range items {
		item := &items[i]

		code, err := generateCode(item, now, next)
		if err != nil {
			return err
		}

		matches = append(matches, report.MatchOutput{
			Label:     item.Label(),
			Code:      code,
			Remaining: otp.RemainingSeconds(item.Period, now),
		})
	}

	if copyCode {
		if err := writeClipboard(matches[0].Code); err != nil {
			return err
		}

		if !raw {
			report.PrintCopied(cmd.Writer, matches[0].Label)
			return nil
		}
	}

	if raw {
		fmt.Fprintln(cmd.Writer, matches[0].Code)
		return nil
	}

	report.PrintMatches(cmd.Writer, matches)

	return nil
}

func waitForMinValidity(
	ctx context.Context,
	errW io.Writer,
	items []vault.Item,
	now time.Time,
	minValidity time.Duration,
) (time.Time, error) {
	var wait time.Duration

	for i := range items {
		item := &items[i]

		period := time.Duration(item.Period) * time.Second
		if minValidity > period {
			return now, errMinValidityExceedsPeriod.Fmt(minValidity, item.Period)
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
		fmt.Fprintln(errW, localize.TWithOpts(&i18n.LocalizeConfig{
			MessageID:    "tui.toast.waiting_next",
			TemplateData: map[string]any{templateSeconds: secs},
		}))
	}

	if err := sleepFunc(ctx, wait); err != nil {
		return now, err
	}

	return nowFunc(), nil
}
