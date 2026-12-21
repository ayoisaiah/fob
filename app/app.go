package app

import (
	"context"
	"fmt"
	"io"
	"net/mail"
	"os"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/config"
)

const (
	flagForceName = "force"
	flagYesName   = "yes"
)

var flagYes = &cli.BoolFlag{
	Name:    flagYesName,
	Aliases: []string{"y"},
	Usage:   "Skip confirmation prompts",
}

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
		Usage:                 "Manage TOTP 2FA codes from the terminal",
		Version:               VersionString,
		EnableShellCompletion: true,
		Commands: []*cli.Command{
			newCodeCmd(),
			&newCmd,
			newImportCmd(),
			newExportCmd(),
			newListCmd(),
			newVaultCmd(),
			&qrCmd,
			&mvCmd,
			&rmCmd,
			newConfigCmd(),
		},
		Action: defaultAction,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "vault",
				Value: config.DefaultVault,
				Usage: "Select the vault to use",
			},
			flagPassword,
			flagPasswordFile,
			flagPasswordStdin,
			flagSearch,
			flagPrivacy,
		},
		UseShortOptionHandling:    true,
		DisableSliceFlagSeparator: true,
		OnUsageError: func(_ context.Context, _ *cli.Command, err error, _ bool) error {
			return apperr.WithExitCode(exitUsage, err)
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
