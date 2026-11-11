package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilotcli"
	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/cli"
	"github.com/dominikbraun/openlune/internal/manifest"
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

	registry, err := adapter.NewRegistry(copilotcli.Adapter{}, claudecode.Adapter{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "openlune: %v\n", err)
		return 1
	}

	planner := planning.Service{
		Loader:   manifest.FileLoader{},
		Registry: registry,
	}
	app, err := openlune.New(openlune.Services{
		Planner:  planner,
		Applier:  application.Service{Planner: planner},
		Verifier: verification.Service{Planner: planner},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "openlune: %v\n", err)
		return 1
	}

	inputInfo, err := os.Stdin.Stat()
	interactive := err == nil && inputInfo.Mode()&os.ModeCharDevice != 0

	return cli.Run(ctx, os.Args[1:], repositoryRoot, app, cli.Options{
		Input:       os.Stdin,
		Output:      os.Stdout,
		ErrorOutput: os.Stderr,
		Interactive: interactive,
	})
}
