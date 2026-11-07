// Package planning owns offline preview computation: validate inputs, compile
// with the selected provider, and compare desired and observed managed state.
// Computation must remain separate from selection persistence and execution.
package planning

import (
	"context"
	"errors"
	"fmt"

	"github.com/dominikbraun/openlune/internal/provider"
)

type Request struct {
	RepositoryRoot string
	ManifestPath   string
	Provider       provider.ID
}

// Result is reserved for a preview, not a saved or approved execution plan.
// Input bindings, changes, and unresolved work will be added with reconciliation.
type Result struct {
	Compilation provider.Compilation
}

// Service reserves the planning boundary. It cannot produce a valid plan until
// manifest validation, target observation, and ownership checks are implemented.
type Service struct{}

func (Service) Plan(ctx context.Context, _ Request) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	return Result{}, fmt.Errorf("plan is not implemented: manifest validation and guarded reconciliation are required: %w", errors.ErrUnsupported)
}
