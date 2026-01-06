package config

import (
	"bufio"
	"os"
	"strings"

	"github.com/urfave/cli/v3"
)

// WithCLIConfig returns an Option that loads configuration from CLI flags.
func WithCLIConfig(cmd *cli.Command) Option {
	return func(c *Config) error {
		return applyNewOpts(cmd, c)
	}
}

// applyNewOpts applies CLI options to the config.
func applyNewOpts(cmd *cli.Command, c *Config) error {
	c.New = &NewOpts{}
	rawName := cmd.Args().First()

	if rawName == "" {
		return errServiceNameRequired
	}

	if before, after, found := strings.Cut(rawName, ":"); found {
		c.New.Name = before
		c.New.Account = after
	} else {
		c.New.Name = rawName
	}

	if cmd.Int("digits") != 0 {
		c.New.Digits = cmd.Int("digits")
	}

	if cmd.Int("counter") != 0 {
		c.New.Counter = cmd.Int("counter")
	}

	if cmd.Args().Len() > 1 {
		c.New.Secret = cmd.Args().Get(1)
	} else {
		stat, _ := os.Stdin.Stat()
		if (stat.Mode() & os.ModeCharDevice) == 0 {
			scanner := bufio.NewScanner(os.Stdin)
			if scanner.Scan() {
				c.New.Secret = strings.TrimSpace(scanner.Text())
			}
		}
	}

	if cmd.Int("period") != 0 {
		c.New.Period = cmd.Int("period")
	}

	if cmd.String("algo") != "" {
		algo, err := parseAlgorithm(cmd.String("algo"))
		if err != nil {
			return err
		}

		c.New.Algorithm = algo
	}

	if cmd.String("type") != "" {
		t, err := parseType(cmd.String("type"))
		if err != nil {
			return err
		}

		c.New.Type = t
	}

	return nil
}
