package app

import (
	"context"
	"fmt"
	"io"
	"net/mail"
	"os"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/pkg/config"
)

const flagForceName = "force"

var VersionString = "dev"

func Get(reader io.Reader, writer, errWriter io.Writer) (*cli.Command, error) {
	app := CreateCLIApp(reader, writer, errWriter)

	app.CustomRootCommandHelpTemplate = cliHelpText(app)

	return app, nil
}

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

func commandConfig(cmd *cli.Command, opts ...config.Option) (*config.Config, error) {
	const baseOptionCount = 2

	base := make([]config.Option, 0, baseOptionCount+len(opts))
	base = append(base, config.WithViperConfig())

	switch {
	case cmd.IsSet("vault"):
		base = append(base, config.WithVault(cmd.String("vault")))
	case os.Getenv("FOB_VAULT") != "":
		base = append(base, config.WithVault(os.Getenv("FOB_VAULT")))
	}

	return config.Init(append(base, opts...)...)
}

func enrollmentCommand(name string) string {
	if name == config.DefaultVault {
		return "fob new"
	}

	return "fob --vault " + name + " new"
}
