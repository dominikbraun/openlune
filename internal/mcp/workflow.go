// Package mcp connects declarations to shared dependency locks and saved launches.
// Planning reads local state. Only explicit apply resolves or installs packages.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/externalcommand"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

const LaunchPath = ".openlune/mcp.json"

type ServerStatus string

const (
	Unresolved ServerStatus = "unresolved (apply must resolve and review before installation)"
	Install    ServerStatus = "install locked tools"
	Reuse      ServerStatus = "reuse verified installation"
	External   ServerStatus = "external (user managed; inherited environment plus literal env)"
)

// Lock combines independent server recipes. Removed server locks are retained.
// Native lock files stay embedded in each portable provision.Lock unchanged.
type Lock struct {
	Version int                       `json:"version"`
	Servers map[string]provision.Lock `json:"servers"`
}

type ServerPlan struct {
	// ConfigurationAction is "create", "update", or empty for unchanged.
	// Unresolved replacements report update while preserving the saved binding
	// until concrete resolution can determine its replacement.
	ConfigurationAction string
	ID                  string
	Recipe              *provision.Recipe
	Lock                *provision.Lock
	RecordPath          string
	Status              ServerStatus
	External            *ExternalLaunch
	Initialization      *initialization.Plan
}

type Plan struct {
	LockPath    string
	BeforeLock  state.Snapshot
	NextLock    Lock
	LockContent []byte
	Servers     []ServerPlan
	LaunchFile  *artifact.File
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
	}

	return recipe
}

// Validate checks literal launch settings without resolving commands or versions.
func Validate(server spec.MCPServer) error {
	if server.Transport != "stdio" {
		return fmt.Errorf("transport must be stdio; HTTP and credentials are not implemented")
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

	if server.Initialize != nil {
		if err := server.Initialize.Validate(server.Install != nil); err != nil {
			return err
		}
	}

	if server.Install != nil {
		return Recipe(server).Validate()
	}

	if !filepath.IsAbs(server.Command) && (strings.ContainsAny(server.Command, "/\\") || server.Command == "." || server.Command == "..") {
		return fmt.Errorf("external command must be an executable name or absolute path")
	}

	return nil
}

func literal(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

func DecodeLock(content []byte) (Lock, error) {
	var lock Lock

	if err := state.DecodeJSON(content, &lock); err != nil {
		return Lock{}, fmt.Errorf("decode shared dependency lock: %w", err)
	}

	if err := lock.Validate(); err != nil {
		return Lock{}, err
	}

	return lock, nil
}

// Validate checks the combined lock and delegates each recipe/native lock to
// provisioning. It does not interpret mise's lock content or read files.
func (lock Lock) Validate() error {
	if lock.Version != 1 || lock.Servers == nil {
		return fmt.Errorf("unsupported shared dependency lock format")
	}

	for id, serverLock := range lock.Servers {
		if id == "" {
			return fmt.Errorf("dependency lock has an empty server ID")
		}

		if err := serverLock.Validate(); err != nil {
			return fmt.Errorf("MCP server %s lock: %w", id, err)
		}
	}

	return nil
}

// Overrides supplies concrete locks and prospective launch state for offline
// checks during apply. Nil fields use the files currently in the workspace.
// InstallationStatuses shares inspected readiness across clients within one plan.
// Supply a new empty map for each plan; never reuse it after filesystem changes.
type Overrides struct {
	Lock                 *Lock
	LaunchState          *state.Snapshot
	InstallationStatuses map[string]ServerStatus
	// ClaimedServers includes retained server IDs used by this client. Bindings
	// absent from current declarations must survive prospective state changes.
	ClaimedServers []string
}

// Prepare reads locks, external prerequisites and installation metadata. It
// returns a new server map with stable launcher commands and shares the remaining
// caller-owned server data without changing it. An override supplies locks
// resolved during this apply, without publishing them first.
func Prepare(ctx context.Context, repositoryRoot, manifestPath, executable string, servers map[string]spec.MCPServer, overrides Overrides) (Plan, map[string]spec.MCPServer, error) {
	workspace, err := state.OpenWorkspace(repositoryRoot)
	if err != nil {
		return Plan{}, nil, err
	}
	defer workspace.Close()

	// Manifest directory aliases are supported. Publish the shared lock through
	// its contained canonical repository path so the writer still rejects links.
	rootPath, err := filepath.EvalSymlinks(repositoryRoot)
	if err != nil {
		return Plan{}, nil, err
	}

	manifestDirectory, err := filepath.EvalSymlinks(filepath.Join(repositoryRoot, filepath.FromSlash(path.Dir(manifestPath))))
	if err != nil {
		return Plan{}, nil, err
	}

	lockDirectory, err := filepath.Rel(rootPath, manifestDirectory)
	if err != nil || lockDirectory == ".." || strings.HasPrefix(lockDirectory, ".."+string(filepath.Separator)) || filepath.IsAbs(lockDirectory) {
		return Plan{}, nil, fmt.Errorf("dependency lock directory must stay within the repository")
	}

	result := Plan{
		LockPath: path.Join(filepath.ToSlash(lockDirectory), "openlune.lock"),
		NextLock: Lock{
			Version: 1,
			Servers: make(map[string]provision.Lock),
		},
	}
	result.BeforeLock, err = workspace.Read(result.LockPath)
	if err != nil {
		return Plan{}, nil, err
	}

	if result.BeforeLock.Exists {
		result.NextLock, err = DecodeLock(result.BeforeLock.Content)
		if err != nil {
			return Plan{}, nil, fmt.Errorf("%s: %w", result.LockPath, err)
		}
	}

	if override := overrides.Lock; override != nil {
		if err := override.Validate(); err != nil {
			return Plan{}, nil, err
		}

		result.NextLock = Lock{
			Version: override.Version,
			Servers: maps.Clone(override.Servers),
		}
	}

	// A client without active declarations still checks its retained bindings
	// against prospective state, without requiring a launcher or installations.
	if len(servers) == 0 && overrides.LaunchState == nil {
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

	if len(servers) != 0 {
		if _, err := workspace.Read(".openlune/provision/.path-check"); err != nil {
			return Plan{}, nil, err
		}

		if !filepath.IsAbs(executable) || strings.Contains(root, "${") || strings.Contains(executable, "${") {
			return Plan{}, nil, fmt.Errorf("MCP needs an absolute OpenLune executable and paths without native ${...} interpolation syntax")
		}

		if err := checkExecutable(executable); err != nil {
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
		launches, err = decodeLaunches(snapshot.Content, root, false)
		if err != nil {
			return Plan{}, nil, err
		}
	}

	if overrides.LaunchState != nil {
		proposed, err := decodeLaunches(overrides.LaunchState.Content, root, true)
		if err != nil {
			return Plan{}, nil, err
		}

		for _, id := range overrides.ClaimedServers {
			if _, active := servers[id]; !active && !reflect.DeepEqual(launches.Servers[id], proposed.Servers[id]) {
				return Plan{}, nil, fmt.Errorf("shared output conflict for retained MCP server %s; restore its declaration before changing its launch binding", id)
			}
		}

		launches = proposed
	}

	resolved := maps.Clone(servers)
	ids := slices.Sorted(maps.Keys(servers))
	// Several server IDs may use the same locked environment. Recheck it on
	// every plan, but inspect it only once within this plan.
	installationStatuses := overrides.InstallationStatuses
	if installationStatuses == nil {
		installationStatuses = make(map[string]ServerStatus)
	}

	for _, id := range ids {
		server := servers[id]
		operation := ServerPlan{ID: id}
		launch := binding{}

		if server.Install == nil {
			environment := initialization.EnvironmentMap(os.Environ())
			maps.Copy(environment, server.Environment)

			command, err := externalcommand.Lookup(root, server.Command, environment["PATH"])
			if err != nil {
				return Plan{}, nil, fmt.Errorf("MCP server %s external prerequisite: %w; install it or declare install.tools", id, err)
			}

			launch.External = &ExternalLaunch{
				Command:     command,
				Arguments:   slices.Clone(server.Arguments),
				Environment: maps.Clone(server.Environment),
			}
			operation.External = launch.External
			operation.Status = External
		} else {
			recipe := Recipe(server)
			operation.Recipe = &recipe
			lock, found := result.NextLock.Servers[id]

			if !found || !SameRecipe(lock.Recipe, recipe) {
				operation.Status = Unresolved
				// Preparation has not chosen the new installation yet. Keep the
				// applied binding in this preview; concrete locks determine the
				// replacement and shared-client agreement at the second review.
				launch = launches.Servers[id]
			} else {
				operation.Lock = &lock
				operation.RecordPath, err = provision.RecordPath(Storage(root), lock)
				if err != nil {
					return Plan{}, nil, err
				}

				relative, err := filepath.Rel(root, operation.RecordPath)
				if err != nil {
					return Plan{}, nil, err
				}

				if status, checked := installationStatuses[operation.RecordPath]; checked {
					operation.Status = status
				} else {
					if _, err := workspace.Read(filepath.ToSlash(relative)); err != nil {
						return Plan{}, nil, err
					}

					_, err = os.Lstat(filepath.Dir(operation.RecordPath))
					if os.IsNotExist(err) {
						operation.Status = Install
					} else if err != nil {
						return Plan{}, nil, err
					} else {
						if _, err := provision.LoadLaunch(ctx, operation.RecordPath); err != nil {
							return Plan{}, nil, fmt.Errorf("MCP server %s: %w", id, err)
						}

						operation.Status = Reuse
					}
					installationStatuses[operation.RecordPath] = operation.Status
				}

				launch.RecordPath = operation.RecordPath
			}
		}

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
		} else if operation.Status == Unresolved {
			operation.ConfigurationAction = "update"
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
		server.Launcher = spec.MCPLauncher{
			Command:   executable,
			Arguments: []string{"mcp", "run", "--root", root, "--server", id},
		}
		resolved[id] = server
		result.Servers = append(result.Servers, operation)
	}

	content, err := json.MarshalIndent(launches, "", "  ")
	if err != nil {
		return Plan{}, nil, err
	}

	result.LaunchFile = &artifact.File{
		Resource: spec.Resource{Kind: spec.MCPLaunchKind},
		Path:     LaunchPath,
		Content:  append(content, '\n'),
	}

	if len(result.NextLock.Servers) != 0 {
		result.LockContent, err = json.MarshalIndent(result.NextLock, "", "  ")
		if err != nil {
			return Plan{}, nil, err
		}

		result.LockContent = append(result.LockContent, '\n')
		// Preserve formatting when no lock semantics changed.
		if result.BeforeLock.Exists {
			previous, _ := DecodeLock(result.BeforeLock.Content)
			if reflect.DeepEqual(previous, result.NextLock) {
				result.LockContent = slices.Clone(result.BeforeLock.Content)
			}
		}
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

// Storage is repository-local and is never shared with contributor mise state.
func Storage(repositoryRoot string) string {
	return filepath.Join(repositoryRoot, ".openlune", "provision")
}
