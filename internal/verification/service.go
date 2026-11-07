// Package verification owns read-only inspection of managed configuration and
// drift. Verification must never install, initialize, repair, or adopt artifacts.
package verification

import (
	"context"
	"errors"
	"fmt"

	"github.com/dominikbraun/openlune/internal/provider"
	"github.com/dominikbraun/openlune/internal/spec"
)

type Request struct {
	RepositoryRoot string
	ManifestPath   string
	Provider       provider.ID
}

type Finding struct {
	Resource spec.Resource
	Path     string
	Message  string
}

type Result struct {
	Findings []Finding
}

type Service struct{}

func (Service) Verify(ctx context.Context, _ Request) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	return Result{}, fmt.Errorf("verify is not implemented: managed-state inspection is required: %w", errors.ErrUnsupported)
}
