package config

import (
	"bufio"
	"os"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/ayoisaiah/fob/internal/account"
)

// WithCLIConfig returns an Option that loads configuration from CLI flags and arguments.
func WithCLIConfig(cmd *cli.Command) Option {
	return func(c *Config) error {
		return applyNewOpts(cmd, c)
	}
}

// applyNewOpts applies CLI options to the config, overriding defaults and imported values.
func applyNewOpts(cmd *cli.Command, c *Config) error {
	if c.New == nil {
		c.New = &account.Entry{}
	}

	if rawName := strings.TrimSpace(cmd.Args().First()); rawName != "" {
		if before, after, found := strings.Cut(rawName, ":"); found {
			c.New.Issuer = strings.TrimSpace(before)
			c.New.Account = strings.TrimSpace(after)
		} else {
			c.New.Issuer = rawName
		}
	}

	if err := account.ValidateLabelLength(c.New.Issuer, c.New.Account); err != nil {
		return err
	}

	if cmd.Args().Len() > 1 {
		c.New.Secret = cmd.Args().Get(1)
	} else if c.New.Secret == "" {
		if stat, err := os.Stdin.Stat(); err == nil && (stat.Mode()&os.ModeCharDevice) == 0 {
			scanner := bufio.NewScanner(os.Stdin)
			if scanner.Scan() {
				c.New.Secret = strings.TrimSpace(scanner.Text())
			}
		}
	}

	if cmd.IsSet("digits") {
		c.New.Digits = cmd.Int("digits")
	}

	if cmd.IsSet("period") {
		c.New.Period = cmd.Int("period")
	}

	if cmd.IsSet("algo") {
		algo, err := account.ParseAlgorithm(cmd.String("algo"))
		if err != nil {
			return err
		}

		c.New.Algorithm = algo
	}

	c.Force = cmd.Bool("force")

	return nil
}
