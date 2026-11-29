package planning

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

type CheckRequest struct {
	RepositoryRoot string
	ManifestPath   string
}

// CheckResult is what every registered client makes of the manifest, in
// client-ID order. Notices name, per stdio server of a committing manifest,
// the declarations that have no effect without OpenLune; they are not failures.
type CheckResult struct {
	Clients []ClientCheck
	Notices []string
}

// ClientCheck is what one client makes of the manifest. Err is why the client
// cannot be set up from it, or committed beside an earlier listed client;
// Deviations are reported for a client that can. Conflicts are the clients it
// cannot be set up beside in one checkout, unless the manifest lists both.
// Stale lists the outputs of a listed client that the working tree does not
// hold as rendered; any of them fails the check.
type ClientCheck struct {
	Client     client.ID
	Deviations []adapter.Deviation
	Conflicts  []SharedConflict
	Stale      []StaleOutput
	Err        error
}

// StaleOutput is a listed client's output that differs from the rendering,
// or is Missing from the working tree. NativeName identifies a
// shared-document entry.
type StaleOutput struct {
	Resource   spec.Resource
	Path       string
	NativeName string
	Missing    bool
	// Unreadable is why the committed file at Path cannot be read in the
	// client's format, which leaves its entries uncompared. Such an output
	// names the file once, with no Resource or NativeName.
	Unreadable error
}

// SharedConflict names another client that renders an output of Resource
// differently from the same manifest. Apply refuses whichever comes second.
type SharedConflict struct {
	Client   client.ID
	Resource spec.Resource
}

// Check renders the manifest for every registered client, in client-ID order.
// It reads the manifest and its sources and, for a committing manifest, the
// working tree's outputs of the listed clients. It does not read a saved
// selection, ownership or installations, and writes nothing, so a clean clone
// gives the same result on every host where Git checks a skill's source and
// its copies out with the same line endings. A manifest that fails to load is
// the returned error.
func (s Service) Check(ctx context.Context, req CheckRequest) (CheckResult, error) {
	if err := ctx.Err(); err != nil {
		return CheckResult{}, err
	}

	if s.Loader == nil || s.Registry == nil {
		return CheckResult{}, fmt.Errorf("planner requires a manifest loader and adapter registry")
	}

	document, err := s.Loader.Load(ctx, manifest.Request{
		RepositoryRoot: req.RepositoryRoot,
		Path:           req.ManifestPath,
	})
	if err != nil {
		return CheckResult{}, err
	}

	var checks []ClientCheck
	var rendered []map[string]desiredOutput
	committed := document.Committed()

	for _, definition := range s.Registry.Definitions() {
		check := ClientCheck{Client: definition.Client}
		compilation, outputs, err := s.checkClient(req.RepositoryRoot, document, definition.Client, &check)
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

		// A listed client that cannot be committed already fails.
		if check.Err == nil && slices.Contains(committed, check.Client) {
			check.Stale, check.Err = s.staleOutputs(req.RepositoryRoot, compilation)
		}

		checks = append(checks, check)
		rendered = append(rendered, outputs)
	}

	if err := ctx.Err(); err != nil {
		return CheckResult{}, err
	}

	result := CheckResult{Clients: checks}

	if committed != nil {
		// Servers are declared alike for every client.
		setup, err := document.Resolve(committed[0])
		if err != nil {
			return CheckResult{}, err
		}

		result.Notices = unusedLaunchDeclarations(setup.MCP)
	}

	return result, nil
}

// staleOutputs compares a listed client's rendering with the working tree by
// the rule for listed outputs, without this checkout's ownership. Each output
// is reconciled on its own, so every differing shared-document entry is named
// and unrelated entries of its document are ignored.
func (s Service) staleOutputs(repositoryRoot string, compilation adapter.Compilation) ([]StaleOutput, error) {
	implementation, err := s.Registry.Lookup(compilation.Client)
	if err != nil {
		return nil, err
	}

	jsonc, _ := implementation.(adapter.JSONCAdapter)

	workspace, err := state.OpenWorkspace(repositoryRoot)
	if err != nil {
		return nil, err
	}
	defer workspace.Close()

	var stale []StaleOutput

	// Without ownership, every output that exists and differs is one this
	// checkout has no record of writing, so Replaced tells it from a missing one.
	compare := func(alone adapter.Compilation, output StaleOutput, snapshot state.Snapshot) {
		result, err := reconcile(alone, Ownership{}, map[string]state.Snapshot{output.Path: snapshot}, nil, jsonc, true, nil)
		if err != nil {
			if !slices.ContainsFunc(stale, func(named StaleOutput) bool { return named.Path == output.Path && named.Unreadable != nil }) {
				stale = append(stale, StaleOutput{
					Path:       output.Path,
					Unreadable: err,
				})
			}

			return
		}

		if len(result.Changes) != 0 {
			output.Missing = len(result.Replaced) == 0
			stale = append(stale, output)
		}
	}

	for _, file := range compilation.Files {
		read := workspace.Read
		if file.Executable != nil {
			read = workspace.ReadExecutable
		}

		snapshot, err := read(file.Path)
		if err != nil {
			return nil, err
		}

		alone := adapter.Compilation{
			Client: compilation.Client,
			Files:  []artifact.File{file},
		}
		output := StaleOutput{
			Resource: file.Resource,
			Path:     file.Path,
		}

		compare(alone, output, snapshot)
	}

	for _, entry := range compilation.Entries {
		snapshot, err := workspace.Read(entry.Path)
		if err != nil {
			return nil, err
		}

		alone := adapter.Compilation{
			Client:  compilation.Client,
			Entries: []artifact.Entry{entry},
		}
		output := StaleOutput{
			Resource:   entry.Resource,
			Path:       entry.Path,
			NativeName: entry.Key,
		}

		compare(alone, output, snapshot)
	}

	slices.SortFunc(stale, func(left, right StaleOutput) int {
		return cmp.Or(cmp.Compare(left.Path, right.Path), cmp.Compare(left.NativeName, right.NativeName))
	})

	return stale, nil
}

// unusedLaunchDeclarations names, per stdio server in ID order, what it
// declares that has no effect when its plain entry is started without
// OpenLune.
func unusedLaunchDeclarations(servers map[string]spec.MCPServer) []string {
	var notices []string

	for _, id := range slices.Sorted(maps.Keys(servers)) {
		server := servers[id]
		if server.Transport != "stdio" {
			continue
		}

		var unused []string
		plural := false

		if server.Install != nil {
			unused = append(unused, "install.tools")
		}

		for _, target := range slices.Sorted(maps.Keys(server.EnvironmentFrom)) {
			switch secrets := len(slices.DeleteFunc(slices.Clone(server.EnvironmentFrom[target]), func(source string) bool { return !strings.HasPrefix(source, "secret:") })); {
			case secrets == 1:
				unused = append(unused, "the secret: source of envFrom."+target)
			case secrets > 1:
				unused = append(unused, "the secret: sources of envFrom."+target)
				plural = true
			}
		}

		if server.Initialize != nil {
			unused = append(unused, "initialize")
		}

		if len(unused) == 0 {
			continue
		}

		verb := "has"
		if plural || len(unused) > 1 {
			verb = "have"
		}

		notices = append(notices, fmt.Sprintf("MCP server %s: %s %s no effect without OpenLune; contributors bring the command and set the variables it reads.", id, joinWords(unused), verb))
	}

	return notices
}

// joinWords lists words as "a, b and c".
func joinWords(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}

	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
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

		_, outputs, err := s.checkClient(repositoryRoot, document, definition.Client, &ClientCheck{})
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
func (s Service) checkClient(repositoryRoot string, document manifest.Manifest, id client.ID, check *ClientCheck) (adapter.Compilation, map[string]desiredOutput, error) {
	setup, err := document.Resolve(id)
	if err != nil {
		return adapter.Compilation{}, nil, err
	}

	implementation, err := s.Registry.Lookup(id)
	if err != nil {
		return adapter.Compilation{}, nil, err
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
		return adapter.Compilation{}, nil, err
	}

	if err := validateSkillOutputSeparation(repositoryRoot, document.Path, setup, compilation); err != nil {
		return adapter.Compilation{}, nil, err
	}

	check.Deviations = compilation.Deviations
	outputs, err := desiredOutputs(compilation)

	return compilation, outputs, err
}
