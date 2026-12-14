package app

import (
	"context"
	"errors"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/report"
)

var (
	errRenameUsage = errors.New(
		"specify the current and new authenticator names (e.g. 'fob mv github:work github:personal')",
	)
	errEmptyIssuer = errors.New("issuer cannot be empty")
)

var mvCmd = cli.Command{
	Name:      "mv",
	Aliases:   []string{"rename"},
	Usage:     localize.T("cmd.mv.usage"),
	ArgsUsage: "<issuer>[:<account>] <new-issuer>[:<new-account>]",
	Action:    mvAction,
}

func parseAccountLabel(raw string) (issuer, account string, err error) {
	trimmed := strings.TrimSpace(raw)
	if before, after, found := strings.Cut(trimmed, ":"); found {
		issuer = strings.TrimSpace(before)
		account = strings.TrimSpace(after)
	} else {
		issuer = trimmed
	}

	if issuer == "" {
		return "", "", errEmptyIssuer
	}

	return issuer, account, nil
}

func mvAction(_ context.Context, cmd *cli.Command) error {
	const expectedArgs = 2
	if cmd.Args().Len() != expectedArgs {
		return errRenameUsage
	}

	oldQuery := strings.TrimSpace(cmd.Args().Get(0))
	newQuery := strings.TrimSpace(cmd.Args().Get(1))

	if oldQuery == "" || newQuery == "" {
		return errRenameUsage
	}

	newIssuer, newAccount, err := parseAccountLabel(newQuery)
	if err != nil {
		return err
	}

	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	if !vault.Exists(cfg.Paths.Vault) {
		return errNoVault.Fmt(enrollmentCommand(cfg.VaultName))
	}

	pass, err := vault.GetMasterPassword(false)
	if err != nil {
		return err
	}

	v, err := vault.OpenExisting(cfg.Paths.Vault, pass)
	if err != nil {
		return err
	}

	target, err := resolveTargetItem(v, oldQuery)
	if err != nil {
		return err
	}

	renamed, err := v.Rename(target.Label(), newIssuer, newAccount)
	if err != nil {
		return err
	}

	report.PrintRenamed(cmd.Writer, target.Label(), renamed.Label())

	return nil
}
