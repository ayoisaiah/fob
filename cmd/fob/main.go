package main

import (
	"context"
	"os"

	"github.com/ayoisaiah/fob/app"
	"github.com/ayoisaiah/fob/report"
)

func main() {
	fob, err := app.Get(os.Stdin, os.Stdout, os.Stderr)
	if err != nil {
		report.Fatal(err)
	}

	if err := fob.Run(context.Background(), os.Args); err != nil {
		report.Fatal(err)
	}
}
