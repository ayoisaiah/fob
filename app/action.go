package app

import (
	"context"
	"fmt"
	"strings"

	// "golang.design/x/clipboard"
	"github.com/ayoisaiah/fob/internal/otp"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
	"github.com/urfave/cli/v3"
)

// defaultAction is the default command (e.g. `fob github`)
func defaultAction(ctx context.Context, cmd *cli.Command) error {
	serviceName := strings.TrimSpace(cmd.Args().First())
	if serviceName == "" {
		// TODO: Launch TUI here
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

	item, ok := v.Get(serviceName)
	if !ok {
		return err
	}

	code, err := otp.GenerateTOTP(item.Secret, item.Period, item.Digits)
	if err != nil {
		return err
	}

	if cmd.Bool("copy") {
		// clipboard.WriteAll(code)
	} else {
		// Just print the code
		fmt.Println(code)
	}

	return nil
}
