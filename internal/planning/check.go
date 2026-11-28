package planning

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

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
// cannot be set up from it, or committed beside an earlier listed client;
// Deviations are reported for a client that can. Conflicts are the clients it
// cannot be set up beside in one checkout, unless the manifest lists both.
type ClientCheck struct {
	Client     client.ID
	Deviations []adapter.Deviation
	Conflicts  []SharedConflict
	Err        error
}

// SharedConflict names another client that renders an output of Resource
// differently from the same manifest. Apply refuses whichever comes second.
type SharedConflict struct {
	Client   client.ID
	Resource spec.Resource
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
	var rendered []map[string]desiredOutput
	committed := document.Committed()

	for _, definition := range s.Registry.Definitions() {
		check := ClientCheck{Client: definition.Client}
		outputs, err := s.checkClient(req.RepositoryRoot, document, definition.Client, &check)
		check.Err = err

		for index, earlier := range rendered {
			for _, identity := range differingOutputs(earlier, outputs) {
				if slices.Contains(committed, check.Client) && slices.Contains(committed, checks[index].Client) {
					check.Err = errors.Join(check.Err, committedConflict(checks[index].Client, check.Client, identity, earlier[identity], outputs[identity]))

					continue
				}

				check.Conflicts = append(check.Conflicts, SharedConflict{
					Client:   checks[index].Client,
					Resource: outputs[identity].resource,
				})
				checks[index].Conflicts = append(checks[index].Conflicts, SharedConflict{
					Client:   check.Client,
					Resource: earlier[identity].resource,
				})
			}
		}

		checks = append(checks, check)
		rendered = append(rendered, outputs)
	}

	return checks, ctx.Err()
}

// checkCommitted fails when two listed clients render a shared output
// differently: the committed file can hold only one of them. A listed client
// that cannot render the manifest at all is left to its own plan to report.
func (s Service) checkCommitted(repositoryRoot string, document manifest.Manifest) error {
	committed := document.Committed()
	var listed []client.ID
	var rendered []map[string]desiredOutput

	for _, definition := range s.Registry.Definitions() {
		if !slices.Contains(committed, definition.Client) {
			continue
		}

		outputs, err := s.checkClient(repositoryRoot, document, definition.Client, &ClientCheck{})
		if err != nil {
			continue
		}

		for index, earlier := range rendered {
			if identities := differingOutputs(earlier, outputs); len(identities) != 0 {
				return committedConflict(listed[index], definition.Client, identities[0], earlier[identities[0]], outputs[identities[0]])
			}
		}

		listed = append(listed, definition.Client)
		rendered = append(rendered, outputs)
	}

	return nil
}

// differingOutputs lists, in identity order, the outputs two clients both
// render but with different contents or executable requirements.
func differingOutputs(earlier, later map[string]desiredOutput) []string {
	var identities []string

	for _, identity := range slices.Sorted(maps.Keys(later)) {
		if other, shared := earlier[identity]; shared && !other.requirements.equal(later[identity].requirements) {
			identities = append(identities, identity)
		}
	}

	return identities
}

// committedConflict names the way out an adapter knows for the output, if any.
func committedConflict(earlier, later client.ID, identity string, earlierOutput, laterOutput desiredOutput) error {
	resource := laterOutput.resource
	if limit := cmp.Or(earlierOutput.sharingLimit, laterOutput.sharingLimit); limit != "" {
		return fmt.Errorf("commit lists %s and %s, which render %s differently for %s %s: %s, or list only one of them", earlier, later, identity, resource.Kind, resource.ID, limit)
	}

	return fmt.Errorf("commit lists %s and %s, which render %s differently for %s %s; list only one of them", earlier, later, identity, resource.Kind, resource.ID)
}

// checkClient records the client's deviations and returns what it renders.
func (s Service) checkClient(repositoryRoot string, document manifest.Manifest, id client.ID, check *ClientCheck) (map[string]desiredOutput, error) {
	setup, err := document.Resolve(id)
	if err != nil {
		return nil, err
	}

	implementation, err := s.Registry.Lookup(id)
	if err != nil {
		return nil, err
	}

	// Without commit, adapters render a stdio server only through its saved
	// launch command. Plan derives that command from the checkout and its
	// installations; this stand-in keeps the result independent of both. A
	// committing repository renders the plain entries it commits.
	for serverID, server := range setup.MCP {
		if server.Transport == "stdio" && document.Committed() == nil {
			server.Launcher = &spec.MCPLauncher{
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

	check.Deviations = compilation.Deviations

	return desiredOutputs(compilation)
}
