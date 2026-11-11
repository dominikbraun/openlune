// Package application applies reviewed configuration one file at a time.
// Partial application is possible; there is no journal or automatic rollback.
package application

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/state"
)

type Confirmation func(context.Context, planning.Result) (bool, error)

type Request struct {
	RepositoryRoot string
	ManifestPath   string
	Client         client.ID
	Confirm        Confirmation
}

type Result struct {
	Changed int
}

type Service struct {
	Planner planning.Service
}

func (s Service) Apply(ctx context.Context, req Request) (Result, error) {
	planRequest := planning.Request{
		RepositoryRoot: req.RepositoryRoot,
		ManifestPath:   req.ManifestPath,
		Client:         req.Client,
	}
	reviewed, err := s.Planner.Plan(ctx, planRequest)
	if err != nil {
		return Result{}, err
	}

	if req.Confirm == nil {
		return Result{}, fmt.Errorf("apply requires review and confirmation; noninteractive use requires --yes")
	}

	approved, err := req.Confirm(ctx, reviewed)
	if err != nil {
		return Result{}, err
	}

	if !approved {
		return Result{}, fmt.Errorf("apply cancelled; no native configuration changed")
	}

	workspace, err := state.OpenWorkspace(req.RepositoryRoot)
	if err != nil {
		return Result{}, err
	}
	defer workspace.Close()

	current, err := s.Planner.Plan(ctx, planRequest)
	if err != nil {
		return Result{}, err
	}

	if !planning.Equal(reviewed, current) {
		return Result{}, fmt.Errorf("configuration changed during review; run apply again")
	}

	if len(current.Changes) == 0 {
		return Result{}, nil
	}

	content, err := json.MarshalIndent(current.NextOwnership, "", "  ")
	if err != nil {
		return Result{}, fmt.Errorf("encode ownership: %w", err)
	}

	result := Result{}
	partial := func(err error) (Result, error) {
		return result, fmt.Errorf("apply stopped after %d native file write(s): %w; files already written are kept; inspect and restore prior owned files or relocate newly created outputs before retrying; no automatic rollback", result.Changed, err)
	}

	for _, change := range current.Changes {
		if err := ctx.Err(); err != nil {
			return partial(err)
		}

		if err := workspace.Replace(change.File.Path, change.Before, change.After.Content, 0644); err != nil {
			return partial(err)
		}

		result.Changed++
	}

	// Ownership is committed last. Failure can leave outputs with old or missing
	// ownership, which the next plan treats as conflicts rather than adopting them.
	if err := ctx.Err(); err != nil {
		return partial(err)
	}

	if err := workspace.Replace(planning.OwnershipPath, current.Ownership, append(content, '\n'), 0600); err != nil {
		return partial(err)
	}

	return result, nil
}
