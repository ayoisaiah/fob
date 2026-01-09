package main

import (
	"context"
	"os"

	"github.com/ayoisaiah/fob/app"
	"github.com/ayoisaiah/fob/report"
)

func main() {
	// config.Init(config.WithViperConfig())

	fob, err := app.Get(os.Stdin, os.Stdout)
	if err != nil {
		report.Fatal(err)
	}

	err = fob.Run(context.Background(), os.Args)
	if err != nil {
		report.Fatal(err)
	}
}
