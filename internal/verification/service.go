// Package verification inspects configuration without repairing or adopting it.
package verification

import (
	"context"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
)

type Request struct {
	RepositoryRoot string
	ManifestPath   string
	Client         client.ID
}

type Finding struct {
	Resource spec.Resource
	Path     string
	Message  string
	// Summary describes required work without internal bookkeeping. Empty uses Message.
	Summary string
}

type Result struct {
	Findings []Finding
	// Environment is the offline preview used for these checks.
	Environment planning.Result
}

type Service struct{ Planner planning.Service }

func (s Service) Verify(ctx context.Context, req Request) (Result, error) {
	plan, err := s.Planner.Plan(ctx, planning.Request{
		RepositoryRoot: req.RepositoryRoot,
		ManifestPath:   req.ManifestPath,
		Client:         req.Client,
	})
	if err != nil {
		return Result{}, err
	}

	result := Result{Environment: plan}

	for _, change := range plan.Changes {
		result.Findings = append(result.Findings, Finding{
			Resource: change.File.Resource,
			Path:     change.File.Path,
			Message:  "declared configuration has not been applied (" + change.Action + ")",
		})
	}

	if plan.OwnershipChanged && len(plan.Changes) == 0 {
		result.Findings = append(result.Findings, Finding{
			Path:    planning.OwnershipPath,
			Message: "client ownership metadata needs updating; run apply",
			Summary: "run apply to finish recording this client’s environment configuration",
		})
	}

	for _, server := range plan.MCP.Servers {
		if server.LaunchPending {
			result.Findings = append(result.Findings, Finding{
				Resource: spec.Resource{
					Kind: spec.MCPKind,
					ID:   server.ID,
				},
				Path:    server.RecordPath,
				Message: "MCP server " + server.ID + " launch command preparation pending; run apply",
			})
		}

		if initializer := server.Initialization; initializer != nil && (initializer.Inputs == nil || initializer.Requirement != initialization.Unchanged) {
			path, _ := initialization.AttemptPath(server.ID)
			message := string(initializer.Requirement)
			if initializer.Inputs == nil {
				message = "command preparation pending; run apply"
			}

			result.Findings = append(result.Findings, Finding{
				Resource: spec.Resource{
					Kind: spec.MCPKind,
					ID:   server.ID,
				},
				Path:    path,
				Message: "MCP server " + server.ID + " initialization: " + message,
			})
		}

		if server.Recipe != nil && server.Status != mcp.Reuse {
			result.Findings = append(result.Findings, Finding{
				Resource: spec.Resource{
					Kind: spec.MCPKind,
					ID:   server.ID,
				},
				Path:    server.RecordPath,
				Message: "MCP server " + server.ID + ": " + string(server.Status),
			})
		}
	}

	return result, nil
}
