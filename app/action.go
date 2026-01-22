package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
	"github.com/ayoisaiah/fob/report"
	"github.com/urfave/cli/v3"
)

var errServiceNotFound = &apperr.Error{Message: "service not found in vault"}

// defaultAction is the default command (e.g. `fob github`)
func defaultAction(ctx context.Context, cmd *cli.Command) error {
	config.Init(config.WithViperConfig(), config.WithCLIConfig(cmd))

	serviceName := strings.TrimSpace(cmd.Args().First())
	if serviceName == "" {
		tuiAction(ctx, cmd)
		return nil
	}

	key, err := vault.GetMasterKey()
	if err != nil {
		return err
	}

	v, err := vault.Load(config.Get().Paths.Vault, key)
	if err != nil {
		return err
	}

	items := v.Find(serviceName)

	for _, item := range items {
		code, err := otp.GenerateTOTP(item.Secret, item.Period, item.Digits)
		if err != nil {
			return err
		}

		report.PrintMatches(item.Label(), fmt.Sprint(code))
	}

	// clipboard.Write(clipboard.FmtText, []byte(code))

	return nil
}
