package app

import (
	"context"
	"fmt"
	"io"
	"net/mail"
	"os"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/localize"
)

const flagForceName = "force"

var VersionString = "dev"

func CreateCLIApp(r io.Reader, w, errW io.Writer) *cli.Command {
	// Override the default version printer
	oldVersionPrinter := cli.VersionPrinter
	cli.VersionPrinter = func(cmd *cli.Command) {
		oldVersionPrinter(cmd)
		v := cmd.Version

		if strings.Contains(v, "nightly") {
			v = "nightly"
		}

		fmt.Fprintf(
			cmd.Writer,
			"https://github.com/ayoisaiah/fob/releases/%s\n",
			v,
		)
	}

	app := &cli.Command{
		Name: "fob",
		Authors: []any{
			&mail.Address{
				Name:    "Ayooluwa Isaiah",
				Address: "ayo@freshman.tech",
			},
		},
		Usage:                 localize.T("app.usage"),
		Version:               VersionString,
		EnableShellCompletion: true,
		Commands: []*cli.Command{
			&newCmd,
			&importCmd,
			&exportCmd,
			&listCmd,
			&vaultsCmd,
			&qrCmd,
			&mvCmd,
			&rmCmd,
			&passwdCmd,
			newKeychainCmd(),
			newConfigCmd(),
		},
		Action: defaultAction,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "vault",
				Value: config.DefaultVault,
				Usage: localize.T("flag.vault.usage"),
			},
			flagCopy,
			flagRaw,
			flagJSON,
			flagNext,
			flagMinValidity,
			flagPassword,
			flagSearch,
			flagPrivacy,
		},
		UseShortOptionHandling:    true,
		DisableSliceFlagSeparator: true,
		OnUsageError: func(_ context.Context, _ *cli.Command, err error, _ bool) error {
			return err
		},
		Writer:    w,
		ErrWriter: errW,
		Reader:    r,
	}

	app.CustomRootCommandHelpTemplate = cliHelpText(app)

	return app
}

func commandConfig(cmd *cli.Command) (*config.Config, error) {
	var vaultName string

	switch {
	case cmd.IsSet("vault"):
		vaultName = cmd.String("vault")
	case os.Getenv("FOB_VAULT") != "":
		vaultName = os.Getenv("FOB_VAULT")
	}

	return config.Load(vaultName)
}

func enrollmentCommand(name string) string {
	if name == config.DefaultVault {
		return "fob new"
	}

	return "fob --vault " + name + " new"
}
