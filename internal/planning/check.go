package planning

import (
	"context"
	"fmt"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/spec"
)

type CheckRequest struct {
	RepositoryRoot string
	ManifestPath   string
}

// ClientCheck is what one client makes of the manifest. Err is why the client
// cannot be set up from it; Deviations are reported for a client that can.
type ClientCheck struct {
	Client     client.ID
	Deviations []adapter.Deviation
	Err        error
}

// Check renders the manifest for every registered client, in client-ID order.
// It reads the manifest and its sources only: it does not read a saved
// selection, ownership, installations or existing outputs, and writes nothing.
// A manifest that fails to load is the returned error.
func (s Service) Check(ctx context.Context, req CheckRequest) ([]ClientCheck, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if s.Loader == nil || s.Registry == nil {
		return nil, fmt.Errorf("planner requires a manifest loader and adapter registry")
	}

	document, err := s.Loader.Load(ctx, manifest.Request{
		RepositoryRoot: req.RepositoryRoot,
		Path:           req.ManifestPath,
	})
	if err != nil {
		return nil, err
	}

	var checks []ClientCheck

	for _, definition := range s.Registry.Definitions() {
		check := ClientCheck{Client: definition.Client}
		check.Deviations, check.Err = s.checkClient(req.RepositoryRoot, document, definition.Client)
		checks = append(checks, check)
	}

	return checks, ctx.Err()
}

func (s Service) checkClient(repositoryRoot string, document manifest.Manifest, id client.ID) ([]adapter.Deviation, error) {
	setup, err := document.Resolve(id)
	if err != nil {
		return nil, err
	}

	implementation, err := s.Registry.Lookup(id)
	if err != nil {
		return nil, err
	}

	// Adapters render a stdio server only through its saved launch command.
	// Plan derives that command from the checkout and its installations; this
	// stand-in keeps the result independent of both.
	for serverID, server := range setup.MCP {
		if server.Transport == "stdio" {
			server.Launcher = spec.MCPLauncher{
				Command:   "openlune",
				Arguments: []string{"mcp", "run", "--server", serverID},
			}
			setup.MCP[serverID] = server
		}
	}

	compilation, err := implementation.Compile(setup)
	if err != nil {
		return nil, err
	}

	if err := validateSkillOutputSeparation(repositoryRoot, document.Path, setup, compilation); err != nil {
		return nil, err
	}

	return compilation.Deviations, nil
}
