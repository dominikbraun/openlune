package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/cli"
	"github.com/dominikbraun/openlune/internal/openlune"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/verification"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	repositoryRoot, err := os.Getwd()

	if err != nil {
		fmt.Fprintf(os.Stderr, "openlune: determine repository root: %v\n", err)
		return 1
	}

	app, err := openlune.New(openlune.Services{
		Planner:  planning.Service{},
		Applier:  application.Service{},
		Verifier: verification.Service{},
	})

	if err != nil {
		fmt.Fprintf(os.Stderr, "openlune: %v\n", err)
		return 1
	}

	return cli.Run(ctx, os.Args[1:], repositoryRoot, app, os.Stdout, os.Stderr)
}
