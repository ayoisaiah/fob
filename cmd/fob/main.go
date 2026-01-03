package main

import (
	"context"
	"log"
	"os"

	"github.com/ayoisaiah/fob/app"
	"github.com/ayoisaiah/fob/pkg/config"
)

func main() {
	config.Init(config.WithViperConfig())

	fob, err := app.Get(os.Stdin, os.Stdout)
	if err != nil {
		log.Fatal(err)
	}

	err = fob.Run(context.Background(), os.Args)
	if err != nil {
		log.Fatal(err)
	}
}
