package app

import (
	"context"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
	"github.com/ayoisaiah/fob/report"
	"github.com/urfave/cli/v3"
)

var newCmd = cli.Command{
	Name:    "new",
	Aliases: []string{"n"},
	Usage:   localize.T("new.usage"),
	Flags: []cli.Flag{
		flagAlgo,
		flagCounter,
		flagDigits,
		flagForce,
		flagPeriod,
		flagType,
	},
	Action: newAction,
}

var (
	flagDigits = &cli.IntFlag{
		Name:    "digits",
		Aliases: []string{"d"},
		Usage:   "Number of digits in the code (6, 7, 8)",
	}

	flagType = &cli.StringFlag{
		Name:    "type",
		Aliases: []string{"t"},
		Usage:   "Type",
	}

	flagCounter = &cli.IntFlag{
		Name:    "counter",
		Aliases: []string{"c"},
		Usage:   "Counter",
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
		Name:    "force",
		Aliases: []string{"f"},
		Usage:   "Overwrite if service already exists",
	}
)

func newAction(ctx context.Context, cmd *cli.Command) error {
	masterKey, err := vault.GetMasterKey()
	if err != nil {
		return err
	}

	cfg := config.Init(
		config.WithViperConfig(),
		config.WithCLIConfig(cmd),
		config.WithClipBoardConfig(cmd),
		config.WithInteractiveConfig(),
	)

	v, err := vault.Load(config.Get().Paths.Vault, masterKey)
	if err != nil {
		return err
	}

	if _, exists := v.Get(cfg.New.Issuer); exists && !cmd.Bool("force") {
		return errDuplicateService.Fmt(cfg.New.Issuer)
	}

	err = v.Add(cfg.New)
	if err != nil {
		return err
	}

	item, _ := v.Get(cfg.New.Issuer)

	report.PrintSuccess(item)

	return nil
}
