package planning

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

type desiredOutput struct {
	resource     spec.Resource
	requirements OutputRequirements
	// unshared is what another client must not require of this output, and why.
	unshared       OutputRequirements
	unsharedReason string
}

// conflictReason is the adapter's explanation when other is exactly the
// output it said this one cannot be shared with.
func (o desiredOutput) conflictReason(other OutputRequirements) string {
	if o.unsharedReason != "" && o.unshared.equal(other) {
		return o.unsharedReason
	}

	return ""
}

func desiredOutputs(compilation adapter.Compilation) (map[string]desiredOutput, error) {
	outputs := make(map[string]desiredOutput)

	for _, file := range compilation.Files {
		outputs[file.Path] = desiredOutput{
			resource: file.Resource,
			requirements: OutputRequirements{
				SHA256:     sha256.Sum256(file.Content),
				Executable: file.Executable,
			},
		}
	}

	for _, entry := range compilation.Entries {
		value, err := decodeJSON(entry.Content)
		if err != nil {
			return nil, fmt.Errorf("decode desired entry %s: %w", entry.Path, err)
		}

		identity := recordIdentity(Record{
			Path:   entry.Path,
			Object: entry.Object,
			Key:    entry.Key,
		})
		output := desiredOutput{
			resource:     entry.Resource,
			requirements: OutputRequirements{SHA256: entryHash(value)},
		}

		if limit := entry.SharingLimit; limit != nil {
			other, err := decodeJSON(limit.Content)
			if err != nil {
				return nil, fmt.Errorf("decode sharing limit of entry %s: %w", entry.Path, err)
			}

			output.unshared = OutputRequirements{SHA256: entryHash(other)}
			output.unsharedReason = limit.Reason
		}

		outputs[identity] = output
	}

	return outputs, nil
}

// sharedAgreements re-renders only clients claiming a selected output. Each
// client's private outputs are left alone. A declaration a client removed but
// has not applied keeps its applied bytes. The shared MCP launch map compares
// each client's bindings so such servers do not prevent changes to unrelated
// server IDs.
func (s Service) sharedAgreements(ctx context.Context, req Request, compilation adapter.Compilation, ownership Ownership, dependencies mcp.Plan, installationStatuses map[string]mcp.ServerStatus) (map[string]OutputRequirements, error) {
	desired, err := desiredOutputs(compilation)
	if err != nil {
		return nil, err
	}

	agreements := make(map[string]OutputRequirements)
	compiled := make(map[client.ID]map[string]desiredOutput)

	for _, record := range ownership.Records {
		identity := recordIdentity(record)
		selected, wanted := desired[identity]
		if !wanted {
			continue
		}

		for _, other := range slices.Sorted(maps.Keys(record.Claims)) {
			if other == req.Client {
				continue
			}

			outputs, found := compiled[other]
			if !found {
				var servers []string

				for _, owned := range ownership.Records {
					if resource, used := owned.Claims[other]; used && resource.Kind == spec.MCPKind {
						servers = append(servers, resource.ID)
					}
				}

				slices.Sort(servers)
				servers = slices.Compact(servers)
				outputs, err = s.clientOutputs(ctx, req.RepositoryRoot, other, ownership.Clients[other].ManifestPath, dependencies, mcp.Overrides{
					InstallationStatuses: installationStatuses,
					ClaimedServers:       servers,
				})
				if err != nil {
					return nil, fmt.Errorf("check shared output %s for client %s: %w", identity, other, err)
				}

				compiled[other] = outputs
			}

			expected := record.requirements()
			if output, active := outputs[identity]; active {
				if output.resource != record.Claims[other] {
					return nil, fmt.Errorf("ownership identity conflict for client %s at %s", other, identity)
				}

				expected = output.requirements
			}

			if !expected.equal(selected.requirements) {
				// An adapter that knows why the entry cannot be shared names the way out.
				if reason := cmp.Or(selected.conflictReason(expected), outputs[identity].conflictReason(selected.requirements)); reason != "" {
					return nil, fmt.Errorf("shared output conflict at %s between clients %s and %s: %s", identity, req.Client, other, reason)
				}

				return nil, fmt.Errorf("shared output conflict at %s: clients %s and %s require different contents or executable requirements; align their manifests before applying", identity, req.Client, other)
			}

			agreements[identity] = expected
		}
	}

	return agreements, nil
}

func (s Service) clientOutputs(ctx context.Context, repositoryRoot string, id client.ID, manifestPath string, dependencies mcp.Plan, overrides mcp.Overrides) (map[string]desiredOutput, error) {
	document, err := s.Loader.Load(ctx, manifest.Request{
		RepositoryRoot: repositoryRoot,
		Path:           manifestPath,
	})
	if err != nil {
		return nil, err
	}

	setup, err := document.Resolve(id)
	if err != nil {
		return nil, err
	}

	// Clients sharing a server ID must agree on its declared recipe before
	// installation or publication.
	for _, selected := range dependencies.Servers {
		server, shared := setup.MCP[selected.ID]
		if !shared {
			continue
		}

		managed := server.Install != nil
		if managed != (selected.Recipe != nil) || managed && !mcp.SameRecipe(*selected.Recipe, mcp.Recipe(server)) {
			return nil, fmt.Errorf("shared output conflict for MCP server %s: client %s requires different installation or launch inputs", selected.ID, id)
		}

		var selectedInitialization any
		if selected.Initialization != nil {
			selectedInitialization = selected.Initialization.Declaration
		}

		selectedBytes, _ := json.Marshal(selectedInitialization)
		otherBytes, _ := json.Marshal(server.Initialize)
		if string(selectedBytes) != string(otherBytes) {
			return nil, fmt.Errorf("shared output conflict for MCP server %s: client %s requires different initialization inputs", selected.ID, id)
		}
	}

	if dependencies.LaunchFile != nil {
		overrides.LaunchState = &state.Snapshot{
			Exists:  true,
			Content: dependencies.LaunchFile.Content,
		}
	}

	prepared, servers, err := mcp.Prepare(ctx, repositoryRoot, s.Executable, s.InstallationStorage, setup.MCP, overrides)
	if err != nil {
		return nil, err
	}

	setup.MCP = servers
	implementation, err := s.Registry.Lookup(id)
	if err != nil {
		return nil, err
	}

	compilation, err := implementation.Compile(setup)
	if err != nil {
		return nil, err
	}

	if prepared.LaunchFile != nil {
		compilation.Files = append(compilation.Files, *prepared.LaunchFile)
	}

	return desiredOutputs(compilation)
}

func canonicalManifestPath(repositoryRoot, name string) (string, error) {
	root, err := filepath.EvalSymlinks(repositoryRoot)
	if err != nil {
		return "", err
	}

	manifestPath, err := filepath.EvalSymlinks(filepath.Join(repositoryRoot, filepath.FromSlash(name)))
	if err != nil {
		return "", err
	}

	relative, err := filepath.Rel(root, manifestPath)
	if err != nil || !safeManifestPath(filepath.ToSlash(relative)) {
		return "", fmt.Errorf("manifest must stay within the repository")
	}

	return filepath.ToSlash(relative), nil
}
