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

	if err := app.CreateCLIApp(os.Stdin, os.Stdout, os.Stderr).Run(ctx, os.Args); err != nil {
		app.Fatal(err)
	}
}
