package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"charm.land/huh/v2"
	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/report"
)

var errRemoveUsage = errors.New("specify an authenticator to remove (e.g. 'fob rm github:work')")

var rmCmd = cli.Command{
	Name:      "rm",
	Aliases:   []string{"remove", "delete"},
	Usage:     localize.T("cmd.rm.usage"),
	ArgsUsage: "<issuer>[:<account>]",
	Flags: []cli.Flag{
		&cli.BoolFlag{
			Name:    flagForceName,
			Aliases: []string{"f"},
			Usage:   "Remove without confirmation",
		},
	},
	Action: rmAction,
}

func rmAction(_ context.Context, cmd *cli.Command) error {
	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	query := strings.TrimSpace(cmd.Args().First())
	if query == "" {
		return errRemoveUsage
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

	target, err := resolveTargetItem(v, query)
	if err != nil {
		return err
	}

	if !cmd.Bool("force") {
		if !isTerminal(os.Stdin) {
			return errors.New(
				"refusing to remove without confirmation in non-interactive mode (use --force)",
			)
		}

		confirmed := false
		form := huh.NewForm(
			huh.NewGroup(
				huh.NewConfirm().
					Title(fmt.Sprintf("Remove authenticator '%s'?", target.Label())).
					Description("This cannot be undone.").
					Affirmative("Remove").
					Negative("Cancel").
					Value(&confirmed),
			),
		)

		if err := form.Run(); err != nil {
			return err
		}

		if !confirmed {
			return nil
		}
	}

	if err := v.Remove(target.Label()); err != nil {
		return err
	}

	report.PrintRemoved(cmd.Writer, target.Label())

	return nil
}

func resolveTargetItem(v *vault.Vault, query string) (vault.Item, error) {
	if exact, ok := v.Get(query); ok {
		return exact, nil
	}

	matches := v.Find(query)
	if len(matches) == 0 {
		return vault.Item{}, errServiceNotFound.Fmt(query)
	}

	if len(matches) > 1 {
		labels := make([]string, len(matches))
		for i := range matches {
			labels[i] = matches[i].Label()
		}

		return vault.Item{}, errAmbiguousMatch.Fmt(query, strings.Join(labels, ", "))
	}

	return matches[0], nil
}
