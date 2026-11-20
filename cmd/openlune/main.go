package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/term"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/antigravity"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/codex"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/adapter/cursor"
	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/cli"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/openlune"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/verification"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	repositoryRoot, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "openlune: determine repository root: %v\n", err)
		return 1
	}

	registry, err := adapter.NewRegistry(
		copilot.Adapter{},
		claudecode.Adapter{},
		codex.Adapter{},
		antigravity.Adapter{},
		cursor.Adapter{},
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "openlune: %v\n", err)
		return 1
	}

	executable, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "openlune: locate executable: %v\n", err)
		return 1
	}

	planner := planning.Service{
		Loader:     manifest.FileLoader{},
		Registry:   registry,
		Executable: executable,
	}
	app := &openlune.OpenLune{
		Planner: planner,
		Applier: application.Service{
			Planner: planner,
			ProvisionerFor: func(root string) (application.Provisioner, error) {
				root, err := filepath.EvalSymlinks(root)
				if err != nil {
					return nil, err
				}

				storage := mcp.Storage(root)
				downloader, err := mise.NewDownloader(storage, &http.Client{Timeout: 2 * time.Minute})
				if err != nil {
					return nil, err
				}

				integration, err := mise.NewClient(downloader.Ensure)
				if err != nil {
					return nil, err
				}

				// Tool state in HOME must survive cache cleanup.
				configuration, err := os.UserConfigDir()
				if err != nil {
					return nil, fmt.Errorf("locate managed HOME storage: %w", err)
				}

				return provision.NewService(storage, filepath.Join(configuration, "openlune", "homes"), integration)
			},
		},
		Verifier: verification.Service{Planner: planner},
	}

	return cli.Run(ctx, os.Args[1:], repositoryRoot, app, cli.Options{
		Input:          os.Stdin,
		Output:         os.Stdout,
		ErrorOutput:    os.Stderr,
		Interactive:    term.IsTerminal(os.Stdin.Fd()),
		OutputTerminal: outputTerminal(os.Stdout),
		ErrorTerminal:  outputTerminal(os.Stderr),
	})
}

func outputTerminal(output *os.File) cli.Terminal {
	terminal := cli.Terminal{IsTerminal: term.IsTerminal(output.Fd()) && os.Getenv("TERM") != "dumb"}

	if !terminal.IsTerminal {
		return terminal
	}

	terminal.Width, _, _ = term.GetSize(output.Fd())
	terminal.Profile = colorprofile.Detect(output, os.Environ())

	// NO_COLOR uses presence of a nonempty value, including "0" and "false".
	if os.Getenv("NO_COLOR") != "" {
		terminal.Profile = colorprofile.ASCII
	}

	return terminal
}
