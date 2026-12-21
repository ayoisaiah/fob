package app

import (
	"context"
	"fmt"
	"io"
	"net/mail"
	"os"
	"strings"
	"sync"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/config"
)

const (
	flagForceName = "force"
	flagYesName   = "yes"

	categoryAccounts   = "ACCOUNTS"
	categoryBackups    = "BACKUPS"
	categoryManagement = "MANAGEMENT"
)

func newYesFlag() *cli.BoolFlag {
	return &cli.BoolFlag{
		Name:    flagYesName,
		Aliases: []string{"y"},
		Usage:   "Skip interactive confirmation",
	}
}

var (
	VersionString      = "dev"
	versionPrinterOnce sync.Once
)

func initVersionPrinter() {
	versionPrinterOnce.Do(func() {
		oldVersionPrinter := cli.VersionPrinter
		cli.VersionPrinter = func(cmd *cli.Command) {
			oldVersionPrinter(cmd)
			v := cmd.Version

			if strings.Contains(v, "nightly") {
				v = "nightly"
			}

			if len(cmd.Authors) > 0 {
				fmt.Fprintf(cmd.Writer, "%s\n", cmd.Authors[0])
			}

			fmt.Fprintf(
				cmd.Writer,
				"https://github.com/ayoisaiah/fob/releases/%s\n",
				v,
			)
		}
	})
}

func CreateCLIApp(r io.Reader, w, errW io.Writer) *cli.Command {
	initVersionPrinter()

	app := &cli.Command{
		Name: "fob",
		Authors: []any{
			&mail.Address{
				Name:    "Ayooluwa Isaiah",
				Address: "ayo@freshman.tech",
			},
		},
		Usage:                 "TOTP authenticator for the terminal",
		Version:               VersionString,
		EnableShellCompletion: true,
		ConfigureShellCompletionCommand: func(c *cli.Command) {
			c.Category = categoryManagement
			c.Hidden = false
		},
		Commands: []*cli.Command{
			newCodeCmd(),
			newNewCmd(),
			newImportCmd(),
			newExportCmd(),
			newListCmd(),
			newVaultCmd(),
			newQRCmd(),
			newMvCmd(),
			newRmCmd(),
			newConfigCmd(),
		},
		Action: defaultAction,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "vault",
				Value: config.DefaultVault,
				Usage: "Select the vault to use",
			},
			&cli.BoolFlag{
				Name:  "password",
				Usage: "Prompt for the vault password instead of using the keychain",
			},
			&cli.StringFlag{
				Name:  "password-file",
				Usage: "Read the vault password from a file (must have mode 0600)",
			},
			&cli.BoolFlag{
				Name:  "password-stdin",
				Usage: "Read the vault password from stdin",
			},
			&cli.BoolFlag{
				Name:    "search",
				Aliases: []string{"s"},
				Usage:   "Open the TUI with search focused",
				Local:   true,
			},
			&cli.BoolFlag{
				Name:  "privacy",
				Usage: "Hide codes in the TUI until copied or revealed",
				Local: true,
			},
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

	attachSubcommandUsageHandlers(app)

	return app
}

func attachSubcommandUsageHandlers(cmd *cli.Command) {
	for _, sub := range cmd.Commands {
		if len(sub.Commands) > 0 && sub.Action == nil {
			sub.Action = func(_ context.Context, c *cli.Command) error {
				if unknown := c.Args().First(); unknown != "" {
					return apperr.WithExitCode(
						exitUsage,
						fmt.Errorf("unknown command %q for %q", unknown, c.FullName()),
					)
				}

				return cli.ShowSubcommandHelp(c)
			}
		}

		attachSubcommandUsageHandlers(sub)
	}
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
