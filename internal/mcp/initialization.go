package mcp

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"

	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/spec"
)

func prepareInitialization(ctx context.Context, repositoryRoot, id string, server spec.MCPServer, operation ServerPlan, previous binding) (initialization.Plan, error) {
	var inputs *initialization.Inputs

	if server.Install == nil {
		selected, err := initialization.ExternalInputs(repositoryRoot, id, *server.Initialize, server.Environment, initialization.EnvironmentMap(os.Environ()))
		if err != nil {
			return initialization.Plan{}, err
		}

		inputs = &selected
	} else if operation.Status == Reuse {
		launch, err := provision.LoadCommandWithEnvironment(ctx, operation.RecordPath, server.Initialize.Command, server.Environment, server.Initialize.Environment)
		if err == nil {
			identity, err := provision.InitializationIdentity(ctx, operation.RecordPath)
			if err != nil {
				return initialization.Plan{}, err
			}

			inputs = &initialization.Inputs{
				ServerID:          id,
				RepositoryRoot:    repositoryRoot,
				Declaration:       *server.Initialize,
				Executable:        launch.Command,
				Environment:       initialization.EnvironmentMap(launch.Environment),
				InstallationID:    identity,
				ServerEnvironment: maps.Clone(server.Environment),
			}
		} else if !errors.Is(err, provision.ErrCommandLookupMissing) {
			return initialization.Plan{}, fmt.Errorf("MCP server %s initializer command: %w", id, err)
		}
	}

	// Saved bindings can prove that a legacy success differs only in shadowed
	// declarations. The historical digest must match these reconstructed inputs.
	if inputs != nil && previous.Initialize != nil {
		old := *inputs
		old.Declaration = *previous.Initialize

		if previous.External != nil && inputs.InstallationID == "" {
			reconstructed, err := initialization.ExternalInputs(repositoryRoot, id, *previous.Initialize, previous.External.Environment, initialization.EnvironmentMap(os.Environ()))
			if err == nil {
				old = reconstructed
				inputs.PreviousInputs = &old
			}
		} else if previous.RecordPath == operation.RecordPath && inputs.InstallationID != "" {
			launch, err := provision.LoadCommand(ctx, previous.RecordPath, previous.Initialize.Command, previous.Initialize.Environment)
			if err == nil {
				old.Executable = launch.Command
				old.Environment = initialization.EnvironmentMap(launch.Environment)

				saved, specError := provision.SavedLaunchSpec(ctx, previous.RecordPath)
				if specError != nil {
					return initialization.Plan{}, specError
				}

				old.ServerEnvironment = saved.Environment
				inputs.PreviousInputs = &old
			}
		}
	}

	return initialization.Preview(repositoryRoot, id, *server.Initialize, inputs)
}
