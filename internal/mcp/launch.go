package mcp

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/initialization"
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
	Managed    *provision.LaunchSpec       `json:"managed,omitempty"`
	Initialize *initialization.Declaration `json:"initialize,omitempty"`
	RecordPath string                      `json:"recordPath,omitempty"`
	External   *ExternalLaunch             `json:"external,omitempty"`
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

func checkExecutable(command string) error {
	info, err := os.Stat(command)
	if err != nil {
		return fmt.Errorf("inspect executable %s: %w", command, err)
	}

	if !info.Mode().IsRegular() || info.Mode().Perm()&0100 == 0 {
		return fmt.Errorf("command %s must be a regular owner-executable file", command)
	}

	return nil
}

// Run launches only saved local state. It does not read a manifest, acquire mise,
// resolve, install or initialize. Stdout belongs entirely to the MCP protocol.
// External commands remain user managed and inherit the client's environment.
func Run(ctx context.Context, repositoryRoot, id string, input io.Reader, output, errorOutput io.Writer) error {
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

		if launch.Managed == nil {
			return provision.Run(ctx, launch.RecordPath, repositoryRoot, input, output, errorOutput)
		}

		selected, err := provision.LoadLaunchSpec(ctx, launch.RecordPath, *launch.Managed)
		if err != nil {
			return err
		}

		return provision.RunLaunch(ctx, selected, repositoryRoot, input, output, errorOutput)
	}

	if err := checkExecutable(launch.External.Command); err != nil {
		return fmt.Errorf("external MCP server %s: %w; restore the prerequisite and run openlune apply", id, err)
	}

	environment := make(map[string]string)

	for _, variable := range os.Environ() {
		name, value, found := strings.Cut(variable, "=")
		if found {
			environment[name] = value
		}
	}

	maps.Copy(environment, launch.External.Environment)
	command := exec.CommandContext(ctx, launch.External.Command, launch.External.Arguments...)
	command.Dir = repositoryRoot
	command.Env = make([]string, 0, len(environment))

	for _, name := range slices.Sorted(maps.Keys(environment)) {
		command.Env = append(command.Env, name+"="+environment[name])
	}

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
