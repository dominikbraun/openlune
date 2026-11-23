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

// Finding states a problem relative to its Resource and Path. An empty
// Resource concerns OpenLune's local records rather than a declaration.
type Finding struct {
	Resource spec.Resource
	Path     string
	Message  string
}

type Result struct {
	Findings []Finding
	// Environment is the offline preview used for these checks.
	Environment planning.Result
}

type Service struct{ Planner planning.Service }

// Unapplied describes configuration whose planned action is still pending. A
// shared document reports one finding, so callers use this for the other
// resources that planning marks with an action.
func Unapplied(action string) string {
	switch action {
	case "update":
		return "differs from the manifest"
	case "remove":
		return "no longer declared"
	}

	return "not applied yet"
}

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
			Message:  Unapplied(change.Action),
		})
	}

	// An output another client still uses is kept, so no change names it.
	for _, removed := range plan.Removed {
		if len(removed.KeptFor) == 0 {
			continue
		}

		location := removed.Path
		if removed.NativeName != "" {
			location += " (" + removed.NativeName + ")"
		}

		result.Findings = append(result.Findings, Finding{
			Resource: removed.Resource,
			Path:     location,
			Message:  Unapplied("remove"),
		})
	}

	if plan.OwnershipChanged && len(result.Findings) == 0 {
		result.Findings = append(result.Findings, Finding{
			Path:    planning.OwnershipPath,
			Message: "this client's setup is not recorded yet",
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
				Message: "launch command preparation pending",
			})
		}

		if initializer := server.Initialization; initializer != nil && (initializer.Inputs == nil || initializer.Requirement != initialization.Unchanged) {
			path, _ := initialization.AttemptPath(server.ID)
			message := string(initializer.Requirement)
			if initializer.Inputs == nil {
				message = "command preparation pending"
			}

			result.Findings = append(result.Findings, Finding{
				Resource: spec.Resource{
					Kind: spec.MCPKind,
					ID:   server.ID,
				},
				Path:    path,
				Message: "initialization: " + message,
			})
		}

		if server.Recipe != nil && server.Status != mcp.Reuse {
			result.Findings = append(result.Findings, Finding{
				Resource: spec.Resource{
					Kind: spec.MCPKind,
					ID:   server.ID,
				},
				Path:    server.RecordPath,
				Message: "declared tools are not installed",
			})
		}
	}

	return result, nil
}
