// Package cli handles argument parsing, presentation, and exit status. It does
// not compile specs, perform provisioning, or write native configuration.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/provider"
	"github.com/dominikbraun/openlune/internal/verification"
)

// Application is consumed by the CLI and fulfilled by openlune.OpenLune.
type Application interface {
	Plan(context.Context, planning.Request) (planning.Result, error)
	Apply(context.Context, application.Request) (application.Result, error)
	Verify(context.Context, verification.Request) (verification.Result, error)
}

// Run returns an exit code without terminating the process. repositoryRoot is
// supplied by the entry point; it is not discovered or changed during parsing.
func Run(ctx context.Context, args []string, repositoryRoot string, app Application, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(stdout, "Usage: openlune <plan|apply|verify> [--manifest path] [--provider integration]")
		fmt.Fprintln(stdout, "Project foundation: workflow commands and provider compilation are not implemented yet.")
		return 0
	}

	command := args[0]

	if command != "plan" && command != "apply" && command != "verify" {
		fmt.Fprintf(stderr, "openlune: unknown command %q; run openlune --help\n", command)
		return 2
	}

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	manifestPath := flags.String("manifest", manifest.DefaultPath, "manifest path relative to the repository")
	providerID := flags.String("provider", "", "provider integration (no automatic default)")

	if err := flags.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}

		return 2
	}

	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "openlune %s: unexpected arguments %q\n", command, flags.Args())
		return 2
	}

	var err error

	switch command {
	case "plan":
		_, err = app.Plan(ctx, planning.Request{
			RepositoryRoot: repositoryRoot,
			ManifestPath:   *manifestPath,
			Provider:       provider.ID(*providerID),
		})
	case "apply":
		_, err = app.Apply(ctx, application.Request{
			RepositoryRoot: repositoryRoot,
			ManifestPath:   *manifestPath,
			Provider:       provider.ID(*providerID),
		})
	case "verify":
		_, err = app.Verify(ctx, verification.Request{
			RepositoryRoot: repositoryRoot,
			ManifestPath:   *manifestPath,
			Provider:       provider.ID(*providerID),
		})
	}

	if err != nil {
		fmt.Fprintf(stderr, "openlune %s: %v\n", command, err)
		return 1
	}

	return 0
}
