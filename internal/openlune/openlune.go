// Package openlune exposes the command-facing application service. Specialized
// services own the work; presentation and prompting belong to the CLI.
package openlune

import (
	"context"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/verification"
)

// OpenLune delegates command operations to explicitly supplied services.
// The CLI depends on its own Application interface; service wiring is concrete.
type OpenLune struct {
	Planner  planning.Service
	Applier  application.Service
	Verifier verification.Service
}

func (a *OpenLune) Plan(ctx context.Context, req planning.Request) (planning.Result, error) {
	return a.Planner.Plan(ctx, req)
}

func (a *OpenLune) Apply(ctx context.Context, req application.Request) (application.Result, error) {
	return a.Applier.Apply(ctx, req)
}

func (a *OpenLune) Verify(ctx context.Context, req verification.Request) (verification.Result, error) {
	return a.Verifier.Verify(ctx, req)
}

func (a *OpenLune) Check(ctx context.Context, req planning.CheckRequest) ([]planning.ClientCheck, error) {
	return a.Planner.Check(ctx, req)
}
