package mcp

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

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

func decodeLaunches(content []byte, repositoryRoot string) (launches, error) {
	var saved launches

	if err := state.DecodeJSON(content, &saved); err != nil {
		return launches{}, fmt.Errorf("decode %s: %w", LaunchPath, err)
	}

	if saved.Version != 1 || saved.RepositoryRoot != repositoryRoot || saved.Servers == nil {
		return launches{}, fmt.Errorf("%s has an unsupported version or repository location; inspect it before applying", LaunchPath)
	}

	for id, launch := range saved.Servers {
		if id == "" || (launch.RecordPath == "") == (launch.External == nil) {
			return launches{}, fmt.Errorf("invalid saved launch for MCP server %s", id)
		}

		var environment map[string]string

		if launch.Managed != nil {
			environment = launch.Managed.Environment
		} else if launch.External != nil {
			environment = launch.External.Environment
		}

		if err := validateEnvironmentFrom(environment, launch.EnvironmentFrom, launch.RecordPath != ""); err != nil {
			return launches{}, fmt.Errorf("MCP server %s saved launch: %w", id, err)
		}

		if launch.Initialize != nil {
			if err := launch.Initialize.Validate(launch.RecordPath != ""); err != nil {
				return launches{}, fmt.Errorf("MCP server %s saved initialization: %w", id, err)
			}
		}

		if launch.Managed != nil {
			if launch.RecordPath == "" {
				return launches{}, fmt.Errorf("managed settings require an installation for MCP server %s", id)
			}
			if err := launch.Managed.Validate(); err != nil {
				return launches{}, err
			}
		}

		if launch.RecordPath != "" {
			relative, err := filepath.Rel(Storage(repositoryRoot), launch.RecordPath)
			components := strings.Split(filepath.ToSlash(relative), "/")
			if err != nil || !filepath.IsAbs(launch.RecordPath) || len(components) != 3 || components[0] != "installations" || len(components[1]) != 64 || components[2] != "launch.json" || filepath.Clean(launch.RecordPath) != launch.RecordPath {
				return launches{}, fmt.Errorf("invalid managed launch path for MCP server %s", id)
			}
		} else {
			if !filepath.IsAbs(launch.External.Command) {
				return launches{}, fmt.Errorf("external MCP server %s needs an absolute command", id)
			}

			if err := Validate(spec.MCPServer{
				Transport:   "stdio",
				Command:     launch.External.Command,
				Arguments:   launch.External.Arguments,
				Environment: launch.External.Environment,
			}); err != nil {
				return launches{}, fmt.Errorf("external MCP server %s: %w", id, err)
			}
		}
	}

	return saved, nil
}

// Run launches only saved local state. It does not read a manifest, acquire mise,
// resolve packages, install or initialize. Stdout belongs entirely to the MCP
// protocol. External commands remain user managed and inherit the client's environment.
func Run(ctx context.Context, repositoryRoot, id string, input io.Reader, output, errorOutput io.Writer) error {
	return (Runner{Secrets: credentialstore.OS{}}).Run(ctx, repositoryRoot, id, input, output, errorOutput)
}

// Runner allows credential storage to be supplied without changing launch state.
type Runner struct {
	Secrets credentialstore.Store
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

	saved, err := decodeLaunches(snapshot.Content, repositoryRoot)
	if err != nil {
		return err
	}

	launch, exists := saved.Servers[id]
	if !exists {
		return fmt.Errorf("MCP server %q has no saved launch; run openlune apply", id)
	}

	if launch.RecordPath != "" {
		relative, err := filepath.Rel(repositoryRoot, launch.RecordPath)
		if err != nil {
			return err
		}

		if _, err := workspace.Read(filepath.ToSlash(relative)); err != nil {
			return err
		}

		var selected provision.Launch

		if launch.Managed == nil {
			selected, err = provision.LoadLaunch(ctx, launch.RecordPath)
		} else {
			selected, err = provision.LoadLaunchSpec(ctx, launch.RecordPath, *launch.Managed)
		}
		if err != nil {
			return err
		}

		if launch.Managed == nil && len(launch.EnvironmentFrom) != 0 {
			savedSpec, err := provision.SavedLaunchSpec(ctx, launch.RecordPath)
			if err != nil {
				return err
			}

			if err := validateEnvironmentFrom(savedSpec.Environment, launch.EnvironmentFrom, true); err != nil {
				return fmt.Errorf("MCP server %s saved launch: %w", id, err)
			}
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

	command, err := processcommand.CommandContext(ctx, repositoryRoot, launch.External.Command, launch.External.Arguments...)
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

	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("run external MCP server %s: %w", id, ctx.Err())
		}

		return fmt.Errorf("run external MCP server %s: %w", id, err)
	}

	return nil
}
