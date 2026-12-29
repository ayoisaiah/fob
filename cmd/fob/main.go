package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/ayoisaiah/fob/app"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	cmd := app.CreateCLIApp(os.Stdin, os.Stdout, os.Stderr)
	if err := cmd.Run(ctx, os.Args); err != nil {
		app.FatalForCommand(cmd, err)
	}
}
