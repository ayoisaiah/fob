package app

import (
	"fmt"
	"strings"

	"github.com/pterm/pterm"
	"github.com/urfave/cli/v3"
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

%s
  %s
`,
		app.Name,
		app.Version,
		app.Authors[0],
		app.Usage,
		pterm.Bold.Sprintf("USAGE"),
		"fob [global options] [command [command options] | query]",
		pterm.Bold.Sprintf("COMMANDS"),
		commands.String(),
		pterm.Bold.Sprintf("OPTIONS"),
		options.String(),
		pterm.Bold.Sprintf("ENVIRONMENT"),
		envHelp(),
		pterm.Bold.Sprintf("EXIT CODES"),
		exitCodesHelp(),
		pterm.Bold.Sprintf("LEARN MORE"),
		"Run 'fob <command> --help' for details on any command.",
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
		"Select the default vault when --vault is not set",
		pterm.Green("FOB_PASS"),
		"Vault master password for non-interactive unlock",
		pterm.Green("FOB_NEW_PASS"),
		"New vault password for 'fob vault passwd'",
		pterm.Green("FOB_BACKUP_PASS"),
		"Password for encrypted backups during import/export",
		pterm.Green("NO_COLOR"),
		"Disable ANSI colors in CLI output",
	)
}

func exitCodesHelp() string {
	return fmt.Sprintf(
		"  %s    ok\n"+
			"  %s    error (anything not listed below)\n"+
			"  %s    no matching authenticator\n"+
			"  %s    ambiguous match\n"+
			"  %s    cancelled at a prompt\n"+
			"  %s    unlock failed (wrong password, or keychain refused)\n"+
			"  %s    no vault\n"+
			"  %s    usage error (bad flags or arguments; input needed but no terminal)\n"+
			"  %s    vault busy or changed on disk (safe to retry)\n"+
			"  %s  interrupted (Ctrl-C)",
		pterm.Green("0"),
		pterm.Green("1"),
		pterm.Green("2"),
		pterm.Green("3"),
		pterm.Green("4"),
		pterm.Green("5"),
		pterm.Green("6"),
		pterm.Green("7"),
		pterm.Green("8"),
		pterm.Green("130"),
	)
}
