package app

import (
	"fmt"
	"strings"

	"github.com/pterm/pterm"
	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/localize"
)

func cliHelpText(app *cli.Command) string {
	var commands strings.Builder
	for _, cmd := range app.Commands {
		fmt.Fprintf(&commands, "  %s\n\t%s\n\n", pterm.Green(cmd.Name), cmd.Usage)
	}

	flagVaultHelp := fmt.Sprintf(
		"%s %s",
		pterm.Green("--", "vault"),
		localize.T("flag.vault.usage"),
	)

	flagCopyHelp := fmt.Sprintf(
		"%s, %s %s",
		pterm.Green("-", flagCopy.Aliases[0]),
		pterm.Green("--", flagCopy.Name),
		flagCopy.Usage,
	)

	flagRawHelp := fmt.Sprintf(
		"%s, %s %s",
		pterm.Green("-", flagRaw.Aliases[0]),
		pterm.Green("--", flagRaw.Name),
		flagRaw.Usage,
	)

	flagNextHelp := fmt.Sprintf(
		"%s, %s %s",
		pterm.Green("-", flagNext.Aliases[0]),
		pterm.Green("--", flagNext.Name),
		flagNext.Usage,
	)

	flagMinValidityHelp := fmt.Sprintf(
		"%s %s",
		pterm.Green("--", flagMinValidity.Name),
		flagMinValidity.Usage,
	)

	flagPasswordHelp := fmt.Sprintf(
		"%s %s",
		pterm.Green("--", flagPassword.Name),
		flagPassword.Usage,
	)

	flagSearchHelp := fmt.Sprintf(
		"%s, %s %s",
		pterm.Green("-", flagSearch.Aliases[0]),
		pterm.Green("--", flagSearch.Name),
		flagSearch.Usage,
	)

	flagPrivacyHelp := fmt.Sprintf(
		"%s %s",
		pterm.Green("--", flagPrivacy.Name),
		flagPrivacy.Usage,
	)

	return fmt.Sprintf(`%s %s
%s

%s

Project repository: https://github.com/ayoisaiah/fob

%s
  %s

%s
%s%s
  %s

  %s

  %s

  %s

  %s

  %s

  %s

  %s

%s
  %s

%s
  %s
`,
		app.Name,
		app.Version,
		app.Authors[0],
		app.Usage,
		pterm.Bold.Sprintf("%s", localize.T("help.usage.heading")),
		localize.T("help.usage.text"),
		pterm.Bold.Sprintf("%s", localize.T("help.commands.heading")),
		commands.String(),
		pterm.Bold.Sprintf("%s", localize.T("help.options.heading")),
		flagVaultHelp,
		flagCopyHelp,
		flagRawHelp,
		flagNextHelp,
		flagMinValidityHelp,
		flagPasswordHelp,
		flagSearchHelp,
		flagPrivacyHelp,
		pterm.Bold.Sprintf("%s", localize.T("help.env.heading")),
		envHelp(),
		pterm.Bold.Sprintf("%s", localize.T("help.learn_more.heading")),
		localize.T("help.learn_more.text"),
	)
}

func envHelp() string {
	return fmt.Sprintf(`%s
	%s

  %s
	%s

  %s
	%s

  %s
	%s

  %s
	%s`,
		pterm.Green("FOB_VAULT"),
		localize.T("help.env.vault"),
		pterm.Green("FOB_PASS"),
		localize.T("help.env.pass"),
		pterm.Green("FOB_NEW_PASS"),
		localize.T("help.env.new_pass"),
		pterm.Green("FOB_BACKUP_PASS"),
		localize.T("help.env.backup_pass"),
		pterm.Green("NO_COLOR"),
		localize.T("help.color.text"),
	)
}
