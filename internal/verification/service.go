// Package verification inspects configuration without repairing or adopting it.
package verification

import (
	"context"

	"github.com/dominikbraun/openlune/internal/client"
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
}

type Result struct{ Findings []Finding }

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

	result := Result{}

	for _, change := range plan.Changes {
		result.Findings = append(result.Findings, Finding{
			Resource: change.File.Resource,
			Path:     change.File.Path,
			Message:  "declared configuration has not been applied (" + change.Action + ")",
		})
	}

	return result, nil
}
