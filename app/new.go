package app

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/charmbracelet/huh"
	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
	"github.com/ayoisaiah/fob/report"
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
	cfg, err := commandConfig(cmd,
		config.WithClipBoardConfig(ctx, cmd),
		config.WithCLIConfig(cmd),
		config.WithInteractiveConfig(),
	)
	if err != nil {
		return err
	}

	if validateErr := otp.ValidateParams(
		cfg.New.Secret,
		cfg.New.Period,
		cfg.New.Digits,
	); validateErr != nil {
		return validateErr
	}

	if cfg.New.ImportedFromClipboard && isTerminal(os.Stdin) {
		ok, confirmErr := confirmImportedAccount(cfg.New)
		if confirmErr != nil {
			return confirmErr
		}

		if !ok {
			return errEnrollmentCancelled
		}
	}

	creating := !vault.Exists(cfg.Paths.Vault)

	masterPass, err := vault.GetMasterPassword(creating)
	if err != nil {
		return err
	}

	v, err := vault.Load(cfg.Paths.Vault, masterPass)
	if err != nil {
		return err
	}

	if addErr := v.Add(cfg.New); addErr != nil {
		return addErr
	}

	item, ok := v.Get(cfg.New.Label())
	if !ok {
		return fmt.Errorf(
			"item '%s' missing immediately after save",
			cfg.New.Label(),
		)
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

	report.PrintSuccess(cmd.Writer, &item, code)

	return nil
}

func isTerminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

func confirmImportedAccount(o *config.NewOpts) (bool, error) {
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
