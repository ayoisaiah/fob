package app

import (
	"context"
	"fmt"
	"io"
	"net/mail"
	"strings"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/urfave/cli/v3"
)

var VersionString = "unset"

func Get(reader io.Reader, writer io.Writer) (*cli.Command, error) {
	app := CreateCLIApp(reader, writer)

	return app, nil
}

func CreateCLIApp(r io.Reader, w io.Writer) *cli.Command {
	// Override the default version printer
	oldVersionPrinter := cli.VersionPrinter
	cli.VersionPrinter = func(cmd *cli.Command) {
		oldVersionPrinter(cmd)
		v := cmd.Version

		if strings.Contains(v, "nightly") {
			v = "nightly"
		}

		fmt.Fprint(
			w,
			"https://github.com/ayoisaiah/fob/releases/"+v,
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
			&pasteCmd,
		},
		Action:                    defaultAction,
		Flags:                     []cli.Flag{},
		UseShortOptionHandling:    true,
		DisableSliceFlagSeparator: true,
		OnUsageError: func(_ context.Context, _ *cli.Command, err error, _ bool) error {
			return err
		},
		Writer: w,
		Reader: r,
	}

	// Override the default help template
	// app.CustomRootCommandHelpTemplate = helpText(app)

	return app
}
