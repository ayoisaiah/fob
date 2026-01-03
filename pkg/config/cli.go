package config

import "github.com/urfave/cli/v3"

type newOpts struct {
	Account   string
	Digits    int
	Period    int
	Algorithm string
	Force     bool
}

// CLIOptions represents command-line configuration options.
type CLIOptions struct {
	New newOpts
}

// WithCLIConfig returns an Option that loads configuration from CLI flags.
func WithCLIConfig(cmd *cli.Command) Option {
	return func(c *Config) error {
		opts := CLIOptions{
			New: newOpts{
				Account:   cmd.String("account"),
				Algorithm: cmd.String("algo"),
				Digits:    cmd.Int("digits"),
				Period:    cmd.Int("period"),
				Force:     cmd.Bool("force"),
			},
		}

		return applyCLIOptions(c, opts)
	}
}

// applyCLIOptions applies CLI options to the config.
func applyCLIOptions(c *Config, opts CLIOptions) error {
	if opts.New.Digits != 0 {
		c.Digits = opts.New.Digits
	}

	if opts.New.Period != 0 {
		c.Period = opts.New.Period
	}

	if opts.New.Algorithm != "" {
		algo, err := parseAlgorithm(opts.New.Algorithm)
		if err != nil {
			return err
		}

		c.Algorithm = algo
	}

	return nil
}
