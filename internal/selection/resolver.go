// Package selection resolves contributor choice separately from manifest
// loading and pure planning. The CLI invokes it before plan/apply; verification
// reads an existing choice without persisting one.
package selection

import (
	"context"
	"fmt"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/state"
)

// Prompt is supplied only by an interactive caller. It must return an explicit
// choice or an error, including cancellation; there is no automatic default.
type Prompt func(context.Context, []client.ID) (client.ID, error)

type Resolver struct {
	Store  state.SelectionStore
	Prompt Prompt
}

type Request struct {
	RepositoryRoot string
	ExplicitClient client.ID
}

// Resolve remembers successful explicit/interactive choices. Persistence errors
// are returned, so callers cannot imply that a choice was remembered when it was not.
func (r Resolver) Resolve(ctx context.Context, req Request) (client.ID, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	if req.RepositoryRoot == "" || r.Store == nil {
		return "", fmt.Errorf("resolve client: repository root and selection store are required")
	}

	id := req.ExplicitClient

	if id == "" {
		saved, err := r.Store.LoadClient(ctx, req.RepositoryRoot)
		if err != nil {
			return "", fmt.Errorf("resolve saved client: %w", err)
		}

		if saved != "" {
			if err := ctx.Err(); err != nil {
				return "", err
			}

			if !saved.Valid() {
				return "", fmt.Errorf("resolve saved client: unknown client %q", saved)
			}

			return saved, nil
		}

		if r.Prompt == nil {
			return "", fmt.Errorf("no client selected: specify --client copilot-cli or --client claude-code in a noninteractive environment")
		}

		id, err = r.Prompt(ctx, []client.ID{client.CopilotCLI, client.ClaudeCode})
		if err != nil {
			return "", fmt.Errorf("select client: %w", err)
		}
	}

	if !id.Valid() {
		return "", fmt.Errorf("select client: unknown client %q", id)
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	if err := r.Store.SaveClient(ctx, req.RepositoryRoot, id); err != nil {
		return "", fmt.Errorf("remember client %q: %w", id, err)
	}

	return id, nil
}
