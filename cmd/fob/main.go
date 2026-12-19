package main

import (
	"context"
	"os"

	"github.com/ayoisaiah/fob/app"
	"github.com/ayoisaiah/fob/report"
)

func main() {
	if err := app.CreateCLIApp(os.Stdin, os.Stdout, os.Stderr).Run(context.Background(), os.Args); err != nil {
		report.Fatal(err)
	}
}
