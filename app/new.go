package app

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"

	"github.com/ayoisaiah/fob/internal/localize"
	"github.com/ayoisaiah/fob/internal/vault"
	"github.com/ayoisaiah/fob/pkg/config"
	"github.com/urfave/cli/v3"
	"golang.org/x/term"
)

var newCmd = cli.Command{
	Name:    "new",
	Aliases: []string{"n"},
	Usage:   localize.T("new.usage"),
	Flags: []cli.Flag{
		flagAlgo,
		flagCounter,
		flagDigits,
		flagForce,
		flagPeriod,
		flagType,
	},
	Action: newAction,
}

var (
	flagDigits = &cli.IntFlag{
		Name:    "digits",
		Aliases: []string{"d"},
		Usage:   "Number of digits in the code (6, 7, 8)",
	}

	flagType = &cli.StringFlag{
		Name:    "type",
		Aliases: []string{"t"},
		Usage:   "Type",
	}

	flagCounter = &cli.IntFlag{
		Name:    "counter",
		Aliases: []string{"c"},
		Usage:   "Counter",
	}

	flagPeriod = &cli.IntFlag{
		Name:    "period",
		Aliases: []string{"p"},
		Usage:   "Time period in seconds between rotations",
	}

	flagAlgo = &cli.StringFlag{
		Name:    "algo",
		Aliases: []string{"a"},
		Usage:   "Hashing algorithm (SHA1, SHA256, or SHA512)",
		Config: cli.StringConfig{
			TrimSpace: true,
		},
	}

	flagForce = &cli.BoolFlag{
		Name:    "force",
		Aliases: []string{"f"},
		Usage:   "Overwrite if service already exists",
	}
)

func newAction(ctx context.Context, cmd *cli.Command) error {
	cfg := config.Init(
		config.WithCLIConfig(cmd),
		config.WithInteractiveConfig(),
	)

	name := cmd.Args().Get(0)

	masterKey, err := vault.GetMasterKey()
	if err != nil {
		return err
	}

	v, err := vault.Load(config.Get().Paths.Vault, masterKey)
	if err != nil {
		return err
	}

	if _, exists := v.Get(name); exists && !cmd.Bool("force") {
		return errDuplicateService.Fmt(name)
	}

	secret := cmd.Args().Get(1)
	if secret == "" {
		secret, err = resolveSecretInput()
		if err != nil {
			return cli.Exit(err.Error(), 1)
		}
	}

	if secret == "" {
		return cli.Exit("Error: Secret key cannot be empty.", 1)
	}

	// 6. Add to Vault
	digits := int(cmd.Int("digits"))
	period := int(cmd.Int("period"))

	// Default flags if not set (urfave/cli defaults are handled, but good to be explicit if 0)
	if digits == 0 {
		digits = 6
	}
	if period == 0 {
		period = 30
	}

	// Validate metadata
	if digits < 6 || digits > 8 {
		return cli.Exit("Error: Digits must be 6, 7, or 8.", 1)
	}

	err = v.Add(cfg.New)
	if err != nil {
		return cli.Exit(fmt.Sprintf("Failed to save to vault: %v", err), 1)
	}

	fmt.Printf(
		"✓ Added '%s' to vault (Digits: %d, Period: %ds)\n",
		name,
		digits,
		period,
	)
	return nil
}

// resolveSecretInput helper handles the logic for Pipes vs Interactive
func resolveSecretInput() (string, error) {
	stat, _ := os.Stdin.Stat()

	// Case A: Data is being piped (e.g. echo "KEY" | fob new)
	if (stat.Mode() & os.ModeCharDevice) == 0 {
		reader := bufio.NewReader(os.Stdin)
		input, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return "", fmt.Errorf("failed to read from stdin: %w", err)
		}
		return strings.TrimSpace(input), nil
	}

	// Case B: Interactive Terminal (Prompt securely)
	fmt.Print("Enter secret key: ")
	byteSecret, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Println() // Force a newline after the hidden input
	if err != nil {
		return "", fmt.Errorf("failed to read password: %w", err)
	}
	return strings.TrimSpace(string(byteSecret)), nil
}
