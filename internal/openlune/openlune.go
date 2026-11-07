// Package openlune exposes the command-facing application service. Specialized
// services own the work; presentation and prompting belong to the CLI.
package openlune

import (
	"context"
	"fmt"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/verification"
)

type Planner interface {
	Plan(context.Context, planning.Request) (planning.Result, error)
}

type Applier interface {
	Apply(context.Context, application.Request) (application.Result, error)
}

type Verifier interface {
	Verify(context.Context, verification.Request) (verification.Result, error)
}

type Services struct {
	Planner  Planner
	Applier  Applier
	Verifier Verifier
}

type OpenLune struct {
	services Services
}

// New requires all command services; there are no implicit implementations.
// Dependencies must be non-nil implementations, including their concrete values.
func New(services Services) (*OpenLune, error) {
	if services.Planner == nil {
		return nil, fmt.Errorf("create OpenLune: planner is required")
	}

	if services.Applier == nil {
		return nil, fmt.Errorf("create OpenLune: applier is required")
	}

	if services.Verifier == nil {
		return nil, fmt.Errorf("create OpenLune: verifier is required")
	}

	return &OpenLune{services: services}, nil
}

func (a *OpenLune) Plan(ctx context.Context, req planning.Request) (planning.Result, error) {
	return a.services.Planner.Plan(ctx, req)
}

func (a *OpenLune) Apply(ctx context.Context, req application.Request) (application.Result, error) {
	return a.services.Applier.Apply(ctx, req)
}

func (a *OpenLune) Verify(ctx context.Context, req verification.Request) (verification.Result, error) {
	return a.services.Verifier.Verify(ctx, req)
}
