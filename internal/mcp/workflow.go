// Package mcp connects declarations to private installations and saved launches.
// Planning reads local state. Only explicit apply installs packages.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/externalcommand"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/processenv"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

const LaunchPath = ".openlune/mcp.json"

type ServerStatus string

const (
	Install  ServerStatus = "install declared tools"
	Reuse    ServerStatus = "reuse verified installation"
	External ServerStatus = "external (user managed; inherited environment plus declared env)"
	Plain    ServerStatus = "plain (the client starts the declared command; nothing is installed or initialized)"
	HTTP     ServerStatus = "HTTP (client connection and authentication)"
)

type ServerPlan struct {
	// ConfigurationAction is "create", "update", or empty for unchanged.
	ConfigurationAction string
	EnvironmentFrom     map[string]spec.EnvironmentSources
	Launch              *provision.LaunchSpec
	LaunchChanged       bool
	LaunchPending       bool
	ID                  string
	URL                 string
	Headers             map[string]string
	HeadersFrom         map[string]spec.HeaderTemplate
	Recipe              *provision.Recipe
	Installation        *provision.Installation
	RecordPath          string
	Status              ServerStatus
	External            *ExternalLaunch
	Initialization      *initialization.Plan
	// Variables lists, sorted, the variables of the client's environment that
	// a plain stdio entry reads in any client.
	Variables []string
}

type Plan struct {
	Servers    []ServerPlan
	LaunchFile *artifact.File
	// LaunchUnused reports that the client declares no stdio server: LaunchFile
	// only drops bindings, and the client has no further use for the file.
	LaunchUnused bool
}

// Recipe copies declared managed requirements and literal launch settings into
// the provisioning contract. It reads and writes no files and resolves no tools.
func Recipe(server spec.MCPServer) provision.Recipe {
	recipe := provision.Recipe{Launch: provision.LaunchSpec{
		Command:     server.Command,
		Arguments:   slices.Clone(server.Arguments),
		Environment: maps.Clone(server.Environment),
	}}

	if server.Install != nil {
		for _, tool := range server.Install.Tools {
			recipe.Tools = append(recipe.Tools, mise.ToolRequirement{
				Tool:           tool.Tool,
				VersionRequest: tool.Version,
			})
		}

		recipe.Environment = maps.Clone(server.Install.Environment)
		recipe.EnvironmentFrom = spec.CloneEnvironmentFrom(server.Install.EnvironmentFrom)
	}

	return recipe
}

// Validate checks declarations without resolving commands, URLs or credentials.
func Validate(server spec.MCPServer) error {
	switch server.Transport {
	case "http":
		if !literal(server.URL) || strings.TrimSpace(server.URL) == "" {
			return fmt.Errorf("url must be nonblank UTF-8 without NUL")
		}

		if server.Command != "" || len(server.Arguments) != 0 || len(server.Environment) != 0 || server.EnvironmentFrom != nil || server.Install != nil || server.Initialize != nil {
			return fmt.Errorf("HTTP servers use url; command, args, env, envFrom, install and initialize apply only to stdio servers")
		}
		// The client owns URL syntax and any native variable interpolation.
		return validateHeaders(server)
	case "stdio":
		if server.URL != "" {
			return fmt.Errorf("url applies only to HTTP servers")
		}

		if server.Headers != nil || server.HeadersFrom != nil {
			return fmt.Errorf("headers and headersFrom apply only to HTTP servers")
		}
	default:
		return fmt.Errorf("transport must be stdio or http")
	}

	if !literal(server.Command) || strings.TrimSpace(server.Command) == "" {
		return fmt.Errorf("command must be nonblank UTF-8 without NUL")
	}

	for _, argument := range server.Arguments {
		if !literal(argument) {
			return fmt.Errorf("args must contain UTF-8 strings without NUL")
		}
	}

	for name, value := range server.Environment {
		if name == "" || strings.ContainsAny(name, "=\x00") || !literal(name) || !literal(value) {
			return fmt.Errorf("env must contain nonempty variable names without = or NUL and UTF-8 values without NUL")
		}
	}

	if err := processenv.ValidateAliases(server.Environment); err != nil {
		return fmt.Errorf("env: %w", err)
	}

	if err := validateEnvironmentFrom(server.Environment, server.EnvironmentFrom, server.Install != nil); err != nil {
		return err
	}

	if server.Initialize != nil {
		if err := initialization.ValidateDeclaration(*server.Initialize, server.Install != nil); err != nil {
			return err
		}
	}

	if server.Install != nil {
		if err := validateEnvironmentFrom(server.Install.Environment, server.Install.EnvironmentFrom, true); err != nil {
			return fmt.Errorf("install %w", err)
		}

		return Recipe(server).Validate()
	}

	return nil
}

func literal(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

// Overrides supplies prospective launch state for offline
// checks during apply. Nil fields use the files currently in the workspace.
// InstallationStatuses shares inspected readiness across clients within one plan.
// Supply a new empty map for each plan; never reuse it after filesystem changes.
type Overrides struct {
	LaunchState          *state.Snapshot
	InstallationStatuses map[string]ServerStatus
	// ClaimedServers lists the server IDs published for this client, including
	// ones its manifest no longer declares. Until the client applies that
	// removal, their bindings must survive prospective state changes.
	ClaimedServers []string
	// RemovedServers lists server IDs no client claims any more. Their saved
	// bindings are dropped so the launcher can no longer start them.
	RemovedServers []string
	// Plain plans stdio servers for a repository that commits generated files:
	// clients start the declared command, so nothing is looked up, installed or
	// initialized, and saved bindings are dropped as for an HTTP server.
	Plain bool
}

// Prepare reads external prerequisites and installation metadata. It
// returns a new server map with stable launcher commands, unless
// overrides.Plain, and shares the remaining caller-owned server data without
// changing it.
//
// A nil locator selects the checkout's own Storage. The locator runs only when
// a managed installation is declared or saved.
func Prepare(ctx context.Context, repositoryRoot, executable string, locate StorageLocator, servers map[string]spec.MCPServer, overrides Overrides) (Plan, map[string]spec.MCPServer, error) {
	workspace, err := state.OpenWorkspace(repositoryRoot)
	if err != nil {
		return Plan{}, nil, err
	}
	defer workspace.Close()

	result := Plan{}

	// A client without active declarations still checks its published bindings
	// against prospective state, without requiring a launcher or installations.
	if len(servers) == 0 && overrides.LaunchState == nil && len(overrides.RemovedServers) == 0 {
		return result, servers, nil
	}

	root, err := filepath.Abs(repositoryRoot)
	if err != nil {
		return Plan{}, nil, err
	}

	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return Plan{}, nil, err
	}

	storage := sync.OnceValues(func() (string, error) {
		return locate.storage(root)
	})

	hasStdio := false
	for _, server := range servers {
		hasStdio = hasStdio || server.Transport == "stdio" && !overrides.Plain
	}

	if hasStdio {
		if locate == nil {
			if _, err := workspace.Read(".openlune/provision/.path-check"); err != nil {
				return Plan{}, nil, err
			}
		}

		if !filepath.IsAbs(executable) || strings.Contains(root, "${") || strings.Contains(executable, "${") {
			return Plan{}, nil, fmt.Errorf("MCP needs an absolute OpenLune executable and paths without native ${...} interpolation syntax")
		}

		if err := externalcommand.Validate(executable); err != nil {
			return Plan{}, nil, fmt.Errorf("OpenLune launcher: %w", err)
		}
	}

	launches := launches{
		Version:        1,
		RepositoryRoot: root,
		Servers:        make(map[string]binding),
	}

	snapshot, err := workspace.Read(LaunchPath)
	if err != nil {
		return Plan{}, nil, err
	}

	if snapshot.Exists {
		launches, err = decodeLaunches(snapshot.Content, root, storage)
		if err != nil {
			return Plan{}, nil, err
		}
	}

	if overrides.LaunchState != nil {
		proposed, err := decodeLaunches(overrides.LaunchState.Content, root, storage)
		if err != nil {
			return Plan{}, nil, err
		}

		for _, id := range overrides.ClaimedServers {
			if _, active := servers[id]; !active && !reflect.DeepEqual(launches.Servers[id], proposed.Servers[id]) {
				return Plan{}, nil, fmt.Errorf("shared output conflict for MCP server %s: that client's manifest no longer declares it, but the removal is not applied; apply that client first, or restore the declaration, before changing the launch binding", id)
			}
		}

		launches = proposed
	}

	resolved := maps.Clone(servers)
	writeLaunches := hasStdio || overrides.LaunchState != nil

	for _, id := range overrides.RemovedServers {
		if _, exists := launches.Servers[id]; exists {
			delete(launches.Servers, id)
			writeLaunches = true
		}
	}

	ids := slices.Sorted(maps.Keys(servers))
	// Several server IDs may use the same private environment. Recheck it on
	// every plan, but inspect it only once within this plan.
	installationStatuses := overrides.InstallationStatuses
	if installationStatuses == nil {
		installationStatuses = make(map[string]ServerStatus)
	}

	for _, id := range ids {
		server := servers[id]
		if server.Transport == "http" || overrides.Plain {
			// A transport change or a plain entry must stop the old saved
			// command from launching.
			if _, exists := launches.Servers[id]; exists {
				delete(launches.Servers, id)
				writeLaunches = true
			}

			operation := ServerPlan{
				ID:          id,
				URL:         server.URL,
				Headers:     server.Headers,
				HeadersFrom: server.HeadersFrom,
				Status:      HTTP,
			}

			if server.Transport == "stdio" {
				operation.Status = Plain
				operation.Launch = &provision.LaunchSpec{
					Command:     server.Command,
					Arguments:   slices.Clone(server.Arguments),
					Environment: maps.Clone(server.Environment),
				}

				// A client that forwards variables only under their own name
				// reads such a target from that name instead.
				variables := adapter.PlainVariables(server)

				for target, sources := range server.EnvironmentFrom {
					if adapter.ReadsOwnName(target, sources) {
						variables = append(variables, target)
					}
				}

				operation.Variables = slices.Compact(slices.Sorted(slices.Values(variables)))
			}

			result.Servers = append(result.Servers, operation)

			continue
		}

		operation := ServerPlan{
			ID:              id,
			EnvironmentFrom: spec.CloneEnvironmentFrom(server.EnvironmentFrom),
		}
		launch := binding{EnvironmentFrom: spec.CloneEnvironmentFrom(server.EnvironmentFrom)}

		if server.Install == nil {
			environment := processenv.Values(initialization.EnvironmentMap(os.Environ()), server.Environment)

			command, err := externalcommand.Lookup(root, server.Command, environment["PATH"], environment["PATHEXT"])
			if err != nil {
				return Plan{}, nil, fmt.Errorf("MCP server %s external prerequisite: %w; install it or declare install.tools", id, err)
			}

			launch.External = &ExternalLaunch{
				Command:     command,
				Arguments:   slices.Clone(server.Arguments),
				Environment: maps.Clone(server.Environment),
			}

			operation.Launch = &provision.LaunchSpec{
				Command:     command,
				Arguments:   slices.Clone(server.Arguments),
				Environment: maps.Clone(server.Environment),
			}
			previousExternal, _ := json.Marshal(launches.Servers[id].External)
			proposedExternal, _ := json.Marshal(launch.External)
			operation.LaunchChanged = !bytes.Equal(previousExternal, proposedExternal)

			operation.External = launch.External
			operation.Status = External
		} else {
			recipe := Recipe(server)
			operation.Recipe = &recipe
			operation.Launch = &recipe.Launch
			launch.Managed = &recipe.Launch
			installation, err := provision.NewInstallation(recipe)
			if err != nil {
				return Plan{}, nil, err
			}

			directory, err := storage()
			if err != nil {
				return Plan{}, nil, err
			}

			// Storage shared between checkouts keeps each checkout's installations
			// and managed HOMEs apart, as the checkout's own storage does.
			if directory != Storage(root) {
				installation.Checkout = root
			}

			operation.Installation = &installation
			operation.RecordPath, err = provision.FindRecordPath(ctx, directory, installation, launches.Servers[id].RecordPath)
			if err != nil {
				return Plan{}, nil, err
			}

			if status, checked := installationStatuses[operation.RecordPath]; checked {
				operation.Status = status
			} else {
				if err := checkRepositoryPath(workspace, root, operation.RecordPath); err != nil {
					return Plan{}, nil, err
				}

				_, err = os.Lstat(filepath.Dir(operation.RecordPath))
				if os.IsNotExist(err) {
					operation.Status = Install
				} else if err != nil {
					return Plan{}, nil, err
				} else {
					err := provision.CheckInstallation(ctx, operation.RecordPath)
					if errors.Is(err, provision.ErrInstallationUnfinished) {
						operation.Status = Install
					} else if err != nil {
						return Plan{}, nil, fmt.Errorf("MCP server %s: %w", id, err)
					} else {
						operation.Status = Reuse
					}
				}
				installationStatuses[operation.RecordPath] = operation.Status
			}

			previous := launches.Servers[id]
			previousSpec := previous.Managed
			desiredJSON, _ := json.Marshal(recipe.Launch)
			previousJSON, _ := json.Marshal(previousSpec)
			operation.LaunchChanged = !bytes.Equal(desiredJSON, previousJSON)
			if operation.Status == Reuse {
				if _, err := provision.LoadLaunchSpec(ctx, operation.RecordPath, recipe.Launch); err != nil {
					if !errors.Is(err, provision.ErrCommandLookupMissing) {
						return Plan{}, nil, fmt.Errorf("MCP server %s launch: %w", id, err)
					}
					operation.LaunchPending = true
				}
			}
			launch.RecordPath = operation.RecordPath
		}

		operation.LaunchChanged = operation.LaunchChanged || !maps.EqualFunc(launches.Servers[id].EnvironmentFrom, launch.EnvironmentFrom, slices.Equal[spec.EnvironmentSources])

		if server.Initialize != nil {
			initializer, err := prepareInitialization(ctx, root, id, server, operation)
			if err != nil {
				return Plan{}, nil, err
			}

			operation.Initialization = &initializer
		}

		launch.Initialize = server.Initialize
		previous, exists := launches.Servers[id]

		if !exists {
			operation.ConfigurationAction = "create"
		} else {
			// Compare persisted settings: omitempty makes nil and empty
			// argument lists and environment maps equivalent in saved bindings.
			previousContent, err := json.Marshal(previous)
			if err != nil {
				return Plan{}, nil, fmt.Errorf("encode saved MCP server %s binding: %w", id, err)
			}

			launchContent, err := json.Marshal(launch)
			if err != nil {
				return Plan{}, nil, fmt.Errorf("encode proposed MCP server %s binding: %w", id, err)
			}

			if !bytes.Equal(previousContent, launchContent) {
				operation.ConfigurationAction = "update"
			}
		}

		launches.Servers[id] = launch
		server.Launcher = &spec.MCPLauncher{
			Command:   executable,
			Arguments: []string{"mcp", "run", "--root", root, "--server", id},
		}
		resolved[id] = server
		result.Servers = append(result.Servers, operation)
	}

	if !writeLaunches {
		return result, resolved, nil
	}

	content, err := json.MarshalIndent(launches, "", "  ")
	if err != nil {
		return Plan{}, nil, err
	}

	result.LaunchUnused = !hasStdio && overrides.LaunchState == nil
	result.LaunchFile = &artifact.File{
		Resource: spec.Resource{Kind: spec.MCPLaunchKind},
		Path:     LaunchPath,
		Content:  append(content, '\n'),
	}

	return result, resolved, nil
}

// SameRecipe compares declared inputs through their portable encoding. Empty
// argument lists and environment maps encode like omission. It resolves no tools.
func SameRecipe(left, right provision.Recipe) bool {
	leftBytes, _ := json.Marshal(left)
	rightBytes, _ := json.Marshal(right)

	return string(leftBytes) == string(rightBytes)
}

// Storage is the checkout's own installation storage, never shared with
// contributor mise state.
func Storage(repositoryRoot string) string {
	return filepath.Join(repositoryRoot, ".openlune", "provision")
}

// StorageLocator returns the absolute, canonical directory that holds a
// checkout's managed installations when it is not the checkout's own Storage.
// Windows uses per-user storage, because nested package paths below a checkout
// exceed its path limit.
type StorageLocator func(repositoryRoot string) (string, error)

func (locate StorageLocator) storage(repositoryRoot string) (string, error) {
	if locate == nil {
		return Storage(repositoryRoot), nil
	}

	directory, err := locate(repositoryRoot)
	if err != nil {
		return "", fmt.Errorf("locate installation storage: %w", err)
	}

	return directory, nil
}

// checkRepositoryPath rejects a path redirected through a symlink inside the
// checkout. Storage outside the checkout is checked by provision when loaded.
func checkRepositoryPath(workspace *state.Workspace, repositoryRoot, name string) error {
	relative, err := filepath.Rel(repositoryRoot, name)
	if err != nil || !filepath.IsLocal(relative) {
		return nil
	}

	_, err = workspace.Read(filepath.ToSlash(relative))

	return err
}
