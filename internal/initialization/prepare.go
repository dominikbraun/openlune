package initialization

import (
	"fmt"
	"maps"
	"runtime"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/externalcommand"
	"github.com/dominikbraun/openlune/internal/processenv"
	"github.com/dominikbraun/openlune/internal/state"
)

// Plan describes initializer work without running a command. Nil Inputs means
// managed command discovery is pending. Before records the latest saved attempt.
type Plan struct {
	Declaration Declaration
	Inputs      *Inputs
	Before      state.Snapshot
	Requirement Requirement
	Decision    Decision
}

// Preview reads the latest attempt and computes reuse requirements. Pending
// managed commands have no matching decision until their inputs are available.
func Preview(repositoryRoot, serverID string, declaration Declaration, inputs *Inputs) (Plan, error) {
	if inputs != nil && (inputs.ServerID != serverID || inputs.RepositoryRoot != repositoryRoot) {
		return Plan{}, fmt.Errorf("initializer inputs must match server %s and its repository root", serverID)
	}

	name, err := AttemptPath(serverID)
	if err != nil {
		return Plan{}, err
	}

	workspace, err := state.OpenWorkspace(repositoryRoot)
	if err != nil {
		return Plan{}, err
	}
	defer workspace.Close()

	before, err := workspace.Read(name)
	if err != nil {
		return Plan{}, err
	}

	var previous *Attempt

	if before.Exists {
		attempt, err := DecodeAttempt(before.Content)
		if err != nil {
			return Plan{}, fmt.Errorf("MCP server %s read %s: %w", serverID, name, err)
		}

		if attempt.ServerID != serverID {
			return Plan{}, fmt.Errorf("MCP server %s initialization attempt belongs to %s", serverID, attempt.ServerID)
		}

		previous = &attempt
	}

	plan := Plan{
		Declaration: declaration,
		Inputs:      inputs,
		Before:      before,
	}

	if inputs != nil {
		plan.Requirement, err = Assess(*inputs, previous)
		if err != nil {
			return Plan{}, err
		}
	} else if previous == nil {
		plan.Requirement = Fresh
	} else if previous.Status != Succeeded {
		plan.Requirement = RetryRequired
	}

	return plan, nil
}

// ExternalInputs selects an external initializer using the supplied inherited
// environment, then overlays server and initializer settings. It reads files to
// check the executable but writes nothing and runs no commands. Returned maps
// and arguments belong to the caller.
func ExternalInputs(repositoryRoot, serverID string, declaration Declaration, serverEnvironment, inherited map[string]string) (Inputs, error) {
	if err := ValidateDeclaration(declaration, false); err != nil {
		return Inputs{}, err
	}

	declaration.Arguments = slices.Clone(declaration.Arguments)
	declaration.Environment = maps.Clone(declaration.Environment)

	environment := processenv.Values(inherited, serverEnvironment, declaration.Environment)

	command, err := externalcommand.Lookup(repositoryRoot, declaration.Command, environment["PATH"], environment["PATHEXT"])
	if err != nil {
		return Inputs{}, fmt.Errorf("MCP server %s initializer: %w", serverID, err)
	}

	inputs := Inputs{
		ServerID:          serverID,
		RepositoryRoot:    repositoryRoot,
		Declaration:       declaration,
		Executable:        command,
		Environment:       environment,
		ServerEnvironment: maps.Clone(serverEnvironment),
	}
	if err := inputs.Validate(); err != nil {
		return Inputs{}, err
	}

	return inputs, nil
}

// EnvironmentMap copies name=value entries into a map. Later entries win.
func EnvironmentMap(entries []string) map[string]string {
	values := make(map[string]string)

	for _, entry := range entries {
		name, value, found := strings.Cut(entry, "=")
		if runtime.GOOS == "windows" && strings.HasPrefix(entry, "=") {
			name, value, found = strings.Cut(entry[1:], "=")
			name = "=" + name
		}

		if found {
			values[processenv.Key(name)] = value
		}
	}

	return values
}
