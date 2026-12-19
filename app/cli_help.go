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

	var options strings.Builder

	for i, flag := range app.Flags {
		if i > 0 {
			options.WriteByte('\n')
		}

		names := flag.Names()
		if len(names) > 1 {
			fmt.Fprintf(
				&options,
				"  %s, %s %s\n",
				pterm.Green("-", names[1]),
				pterm.Green("--", names[0]),
				flagUsage(flag),
			)
		} else {
			fmt.Fprintf(
				&options,
				"  %s %s\n",
				pterm.Green("--", names[0]),
				flagUsage(flag),
			)
		}
	}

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
		options.String(),
		pterm.Bold.Sprintf("%s", localize.T("help.env.heading")),
		envHelp(),
		pterm.Bold.Sprintf("%s", localize.T("help.learn_more.heading")),
		localize.T("help.learn_more.text"),
	)
}

func flagUsage(flag cli.Flag) string {
	if df, ok := flag.(cli.DocGenerationFlag); ok {
		return df.GetUsage()
	}

	return ""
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
