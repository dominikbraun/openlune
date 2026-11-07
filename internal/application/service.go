// Package application owns reviewed execution and centralized native writes.
// Future execution must acquire the repository lock, revalidate reviewed inputs
// and targets, journal completed stages, and preserve unmanaged configuration.
// Provisioning and initialization are separate stages with separate recovery
// guarantees; neither belongs in a provider compiler.
package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/dominikbraun/openlune/internal/provider"
)

// Request locates inputs; it does not authorize mutation. Preparation, review,
// confirmation, and stale-plan binding still need an implementation before
// this service can execute anything. There is intentionally no force bypass.
type Request struct {
	RepositoryRoot string
	ManifestPath   string
	Provider       provider.ID
}

type Result struct{}

type Service struct{}

func (Service) Apply(ctx context.Context, _ Request) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	return Result{}, fmt.Errorf("apply is not implemented: reviewed execution, ownership, locking, and recovery are required: %w", errors.ErrUnsupported)
}
