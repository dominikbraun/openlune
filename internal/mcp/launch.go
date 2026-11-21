package mcp

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/dominikbraun/openlune/internal/credentialstore"
	"github.com/dominikbraun/openlune/internal/externalcommand"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/processcommand"
	"github.com/dominikbraun/openlune/internal/processenv"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

type launches struct {
	Version        int                `json:"version"`
	RepositoryRoot string             `json:"repositoryRoot"`
	Servers        map[string]binding `json:"servers"`
}

type binding struct {
	EnvironmentFrom map[string]spec.EnvironmentSources `json:"envFrom,omitempty"`
	Managed         *provision.LaunchSpec              `json:"managed,omitempty"`
	Initialize      *initialization.Declaration        `json:"initialize,omitempty"`
	RecordPath      string                             `json:"recordPath,omitempty"`
	External        *ExternalLaunch                    `json:"external,omitempty"`
}

// ExternalLaunch saves a user-managed executable and literal settings. Its
// environment overrides are added to the launching client's environment.
type ExternalLaunch struct {
	Command     string            `json:"command"`
	Arguments   []string          `json:"args,omitempty"`
	Environment map[string]string `json:"env,omitempty"`
}

func decodeLaunches(content []byte, repositoryRoot string, storage func() (string, error)) (launches, error) {
	var saved launches

	if err := state.DecodeJSON(content, &saved); err != nil {
		return launches{}, fmt.Errorf("decode %s: %w", LaunchPath, err)
	}

	if saved.Version != 1 || saved.RepositoryRoot != repositoryRoot || saved.Servers == nil {
		return launches{}, fmt.Errorf("decode %s: unsupported version or repository location", LaunchPath)
	}

	for id, launch := range saved.Servers {
		if id == "" || (launch.RecordPath == "") == (launch.External == nil) || (launch.RecordPath == "") != (launch.Managed == nil) {
			return launches{}, fmt.Errorf("decode %s: invalid saved launch for MCP server %s", LaunchPath, id)
		}

		var environment map[string]string

		if launch.Managed != nil {
			environment = launch.Managed.Environment
		} else if launch.External != nil {
			environment = launch.External.Environment
		}

		if err := validateEnvironmentFrom(environment, launch.EnvironmentFrom, launch.RecordPath != ""); err != nil {
			return launches{}, fmt.Errorf("decode %s: MCP server %s saved launch: %w", LaunchPath, id, err)
		}

		if launch.Initialize != nil {
			if err := initialization.ValidateDeclaration(*launch.Initialize, launch.RecordPath != ""); err != nil {
				return launches{}, fmt.Errorf("decode %s: MCP server %s saved initialization: %w", LaunchPath, id, err)
			}
		}

		if launch.Managed != nil {
			if err := launch.Managed.Validate(); err != nil {
				return launches{}, fmt.Errorf("decode %s: MCP server %s: %w", LaunchPath, id, err)
			}
		}

		if launch.RecordPath != "" {
			directory, err := storage()
			if err != nil {
				return launches{}, fmt.Errorf("decode %s: MCP server %s: %w", LaunchPath, id, err)
			}

			relative, err := filepath.Rel(directory, launch.RecordPath)
			components := strings.Split(filepath.ToSlash(relative), "/")
			if err != nil || !filepath.IsAbs(launch.RecordPath) || len(components) != 3 || components[0] != "installations" || components[2] != "launch.json" || filepath.Clean(launch.RecordPath) != launch.RecordPath {
				return launches{}, fmt.Errorf("decode %s: invalid managed launch path for MCP server %s", LaunchPath, id)
			}
		} else {
			if !filepath.IsAbs(launch.External.Command) {
				return launches{}, fmt.Errorf("decode %s: external MCP server %s needs an absolute command", LaunchPath, id)
			}

			if err := Validate(spec.MCPServer{
				Transport:   "stdio",
				Command:     launch.External.Command,
				Arguments:   launch.External.Arguments,
				Environment: launch.External.Environment,
			}); err != nil {
				return launches{}, fmt.Errorf("decode %s: external MCP server %s: %w", LaunchPath, id, err)
			}
		}
	}

	return saved, nil
}

// Runner allows credential storage to be supplied without changing launch state.
// A nil Storage selects the checkout's own Storage. It runs only when a managed
// launch is saved.
type Runner struct {
	Secrets credentialstore.Store
	Storage StorageLocator
}

func (runner Runner) Run(ctx context.Context, repositoryRoot, id string, input io.Reader, output, errorOutput io.Writer) error {
	secrets := runner.Secrets
	if secrets == nil {
		secrets = credentialstore.OS{}
	}

	if !filepath.IsAbs(repositoryRoot) || filepath.Clean(repositoryRoot) != repositoryRoot {
		return fmt.Errorf("MCP launch requires an absolute clean repository root")
	}

	workspace, err := state.OpenWorkspace(repositoryRoot)
	if err != nil {
		return err
	}
	defer workspace.Close()

	snapshot, err := workspace.Read(LaunchPath)
	if err != nil {
		return err
	}

	if !snapshot.Exists {
		return fmt.Errorf("missing saved MCP launches; run openlune apply")
	}

	saved, err := decodeLaunches(snapshot.Content, repositoryRoot, sync.OnceValues(func() (string, error) {
		return runner.Storage.storage(repositoryRoot)
	}))
	if err != nil {
		return err
	}

	launch, exists := saved.Servers[id]
	if !exists {
		return fmt.Errorf("MCP server %q has no saved launch; run openlune apply", id)
	}

	if launch.RecordPath != "" {
		if err := checkRepositoryPath(workspace, repositoryRoot, launch.RecordPath); err != nil {
			return err
		}

		selected, err := provision.LoadLaunchSpec(ctx, launch.RecordPath, *launch.Managed)
		if err != nil {
			return err
		}

		resolved, err := resolveEnvironmentFrom(id, launch.EnvironmentFrom, secrets)
		if err != nil {
			return err
		}

		selected.Environment = processenv.Merge(selected.Environment, resolved)

		return provision.RunLaunch(ctx, selected, repositoryRoot, input, output, errorOutput)
	}

	if err := externalcommand.Validate(launch.External.Command); err != nil {
		return fmt.Errorf("external MCP server %s: %w; restore the prerequisite and run openlune apply", id, err)
	}

	command, err := processcommand.Command(repositoryRoot, launch.External.Command, launch.External.Arguments...)
	if err != nil {
		return fmt.Errorf("prepare external MCP server %s: %w", id, err)
	}

	resolved, err := resolveEnvironmentFrom(id, launch.EnvironmentFrom, secrets)
	if err != nil {
		return err
	}

	command.Env = processenv.Merge(os.Environ(), launch.External.Environment, resolved)

	command.Stdin = input
	command.Stdout = output
	command.Stderr = errorOutput

	if err := processcommand.RunForwardingSignals(ctx, command); err != nil {
		return fmt.Errorf("run external MCP server %s: %w", id, err)
	}

	return nil
}
