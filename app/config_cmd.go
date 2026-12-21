package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/urfave/cli/v3"

	"charm.land/lipgloss/v2"

	"github.com/ayoisaiah/fob/internal/apperr"
	"github.com/ayoisaiah/fob/internal/config"
	"github.com/ayoisaiah/fob/internal/vault"
)

var errNoEditor = errors.New("no editor configured; set VISUAL or EDITOR")

func checkNoConfigArgs(cmd *cli.Command) error {
	if cmd.Args().Present() {
		return apperr.WithExitCode(
			exitUsage,
			fmt.Errorf("config %s takes no arguments", cmd.Name),
		)
	}

	return nil
}

func newConfigCmd() *cli.Command {
	return &cli.Command{
		Name:     "config",
		Category: categoryManagement,
		Usage:    "Manage fob configuration",
		Commands: []*cli.Command{
			{
				Name:   "init",
				Usage:  "Write a default config.yaml if it does not exist",
				Action: configInitAction,
			},
			{
				Name:   "edit",
				Usage:  "Open config.yaml in your editor (creates it if missing)",
				Action: configEditAction,
			},
			{
				Name:   "path",
				Usage:  "Print the path to config.yaml",
				Action: configPathAction,
			},
			{
				Name:   "check",
				Usage:  "Validate config.yaml and report any errors",
				Action: configCheckAction,
			},
		},
	}
}

func configCheckAction(_ context.Context, cmd *cli.Command) error {
	if err := checkNoConfigArgs(cmd); err != nil {
		return err
	}

	cfg, err := config.Load("")
	if err != nil {
		return err
	}

	if _, err := os.Stat(cfg.Paths.Config); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(
				cmd.ErrWriter,
				"No config file found (using defaults): %s\n",
				cfg.Paths.Config,
			)

			return nil
		}

		return err
	}

	t := reportTheme()
	check := lipgloss.NewStyle().Foreground(t.code).Bold(true).Render("✓ Config valid:")
	fmt.Fprintf(reportWriter(cmd.ErrWriter), "%s %s\n", check, cfg.Paths.Config)

	return nil
}

func configInitAction(_ context.Context, cmd *cli.Command) error {
	if err := checkNoConfigArgs(cmd); err != nil {
		return err
	}

	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	created, err := config.EnsureConfigFile(cfg.Paths.Config)
	if err != nil {
		return err
	}

	if created {
		fmt.Fprintf(cmd.ErrWriter, "Created config file: %s\n", cfg.Paths.Config)
		return nil
	}

	fmt.Fprintf(cmd.ErrWriter, "Config file already exists: %s\n", cfg.Paths.Config)

	return nil
}

func configPathAction(_ context.Context, cmd *cli.Command) error {
	if err := checkNoConfigArgs(cmd); err != nil {
		return err
	}

	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	_, err = fmt.Fprintln(cmd.Writer, cfg.Paths.Config)

	return err
}

func configEditAction(ctx context.Context, cmd *cli.Command) error {
	if err := checkNoConfigArgs(cmd); err != nil {
		return err
	}

	cfg, err := commandConfig(cmd)
	if err != nil {
		return err
	}

	if _, err := config.EnsureConfigFile(cfg.Paths.Config); err != nil {
		return err
	}

	editor := strings.TrimSpace(cmp.Or(os.Getenv("VISUAL"), os.Getenv("EDITOR")))
	if editor == "" {
		return fmt.Errorf("%w (config path: %s)", errNoEditor, cfg.Paths.Config)
	}

	parts := strings.Fields(editor)
	if len(parts) == 0 {
		return fmt.Errorf("%w (config path: %s)", errNoEditor, cfg.Paths.Config)
	}

	parts = append(parts, cfg.Paths.Config)
	//nolint:gosec // Editor command is explicitly chosen by the user via VISUAL/EDITOR.
	c := exec.CommandContext(ctx, parts[0], parts[1:]...)
	c.Env = vault.EnvWithoutSecrets(os.Environ())
	c.Stdin = os.Stdin
	c.Stdout = cmd.Writer
	c.Stderr = cmd.ErrWriter

	if err := c.Run(); err != nil {
		return fmt.Errorf("run editor: %w", err)
	}

	// Re-validate after editing so typos are caught right away.
	if _, err := config.Load(""); err != nil {
		return fmt.Errorf("invalid config after edit: %w", err)
	}

	return nil
}
