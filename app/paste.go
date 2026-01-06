package app

import (
	"context"

	"github.com/ayoisaiah/fob/internal/clipboard"
	"github.com/urfave/cli/v3"
)

var pasteCmd = cli.Command{
	Name:    "paste",
	Aliases: []string{"p"},
	// Usage:   localize.T("new.usage"),
	Action: pasteAction,
}

func pasteAction(ctx context.Context, cmd *cli.Command) error {
	_, err := clipboard.ReadQR()
	if err != nil {
		return err
	}

	return nil
}
