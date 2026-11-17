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

func prepareInitialization(ctx context.Context, repositoryRoot, id string, server spec.MCPServer, operation ServerPlan) (initialization.Plan, error) {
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
			identity, err := operation.Installation.Identity()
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

	return initialization.Preview(repositoryRoot, id, *server.Initialize, inputs)
}
