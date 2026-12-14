package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/urfave/cli/v3"
	"golang.design/x/clipboard"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/report"
)

var (
	errServiceNotFound = &apperr.Error{Message: "no matching authenticator found for '%s'"}
	errNoVault         = &apperr.Error{
		Message: "vault does not exist yet. Run '%s' to add an authenticator",
	}
	errFlagNeedsQuery = &apperr.Error{Message: "specify an account when using --raw or --copy"}
	errAmbiguousMatch = &apperr.Error{
		Message: "ambiguous match for '%s': %s (specify issuer:account)",
	}
	errClipboardWrite = &apperr.Error{Message: "clipboard unavailable"}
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
)

var writeClipboard = func(text string) error {
	if err := clipboard.Init(); err != nil {
		return errClipboardWrite.Wrap(err)
	}

	if _, err := clipboard.Write(context.Background(), clipboard.FmtText, []byte(text)); err != nil {
		return errClipboardWrite.Wrap(err)
	}

	return nil
}

// defaultAction is the default command (e.g. `fob` for TUI or `fob github`).
func defaultAction(ctx context.Context, cmd *cli.Command) error {
	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	raw := cmd.Bool("raw")
	copyCode := cmd.Bool("copy")
	serviceName := strings.TrimSpace(cmd.Args().First())

	if serviceName == "" {
		if raw || copyCode {
			return errFlagNeedsQuery
		}

		return tuiAction(ctx, cmd)
	}

	if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault.Fmt(enrollmentCommand(cfg.VaultName))
	}

	pass, err := vault.GetMasterPassword(false)
	if err != nil {
		return err
	}

	v, err := vault.Load(cfg.Paths.Vault, pass)
	if err != nil {
		return err
	}

	items := v.Find(serviceName)
	if len(items) == 0 {
		return errServiceNotFound.Fmt(serviceName)
	}

	if (raw || copyCode) && len(items) > 1 {
		labels := make([]string, len(items))
		for i := range items {
			labels[i] = items[i].Label()
		}

		return errAmbiguousMatch.Fmt(serviceName, strings.Join(labels, ", "))
	}

	now := time.Now()
	matches := make([]report.MatchOutput, 0, len(items))

	for i := range items {
		item := &items[i]

		code, err := otp.GenerateTOTPAt(
			item.Secret,
			item.Period,
			item.Digits,
			item.Algorithm.HashFunc(),
			now,
		)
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
