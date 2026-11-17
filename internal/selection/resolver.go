// Package selection chooses the contributor's client and manifest before command
// execution. Manifest loading and planning do not choose or persist defaults.
package selection

import (
	"context"
	"fmt"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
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
	RepositoryRoot   string
	ExplicitClient   client.ID
	ExplicitManifest string
	// ReadOnly resolves choices without prompting or saving. Verify uses it.
	ReadOnly bool
}

// Resolve selects each explicit value over its saved value. An absent manifest
// uses the default path. Plan/apply save the pair before executing the command;
// ReadOnly requests never prompt or save. Reusing saved choices writes nothing.
// Explicit client selection can replace malformed metadata, using the explicit
// manifest or default path when the old choices cannot be decoded. Save still
// checks state-file paths. This does not confer ownership or approve an apply.
func (r Resolver) Resolve(ctx context.Context, req Request) (state.Selection, error) {
	if err := ctx.Err(); err != nil {
		return state.Selection{}, err
	}

	if req.RepositoryRoot == "" || r.Store == nil {
		return state.Selection{}, fmt.Errorf("resolve selection: repository root and selection store are required")
	}

	saved := state.Selection{}
	if req.ExplicitClient == "" || req.ExplicitManifest == "" {
		var err error

		saved, err = r.Store.LoadSelection(ctx, req.RepositoryRoot)
		if err != nil {
			if req.ExplicitClient == "" {
				return state.Selection{}, fmt.Errorf("resolve saved selection: %w", err)
			}

			saved = state.Selection{}
		}
	}

	chosen := saved
	if req.ExplicitClient != "" {
		chosen.Client = req.ExplicitClient
	}

	if req.ExplicitManifest != "" {
		chosen.ManifestPath = req.ExplicitManifest
	}

	if chosen.ManifestPath == "" {
		chosen.ManifestPath = manifest.DefaultPath
	}

	manifestPath, err := manifest.NormalizePath(chosen.ManifestPath)
	if err != nil {
		return state.Selection{}, fmt.Errorf("select manifest %q: %w; use --manifest to choose another path", chosen.ManifestPath, err)
	}

	chosen.ManifestPath = manifestPath
	if chosen.Client == "" {
		if r.Prompt == nil || req.ReadOnly {
			return state.Selection{}, fmt.Errorf("no client selected: specify --client copilot, claude-code, codex, antigravity, or cursor in a noninteractive environment")
		}

		chosen.Client, err = r.Prompt(ctx, []client.ID{client.Copilot, client.ClaudeCode, client.Codex, client.Antigravity, client.Cursor})
		if err != nil {
			return state.Selection{}, fmt.Errorf("select client: %w", err)
		}
	}

	if !chosen.Client.Valid() {
		return state.Selection{}, fmt.Errorf("select client: unknown client %q", chosen.Client)
	}

	if err := ctx.Err(); err != nil {
		return state.Selection{}, err
	}

	if !req.ReadOnly && (req.ExplicitClient != "" || req.ExplicitManifest != "" || saved.Client == "") {
		if err := r.Store.SaveSelection(ctx, req.RepositoryRoot, chosen); err != nil {
			return state.Selection{}, fmt.Errorf("remember selection: %w", err)
		}
	}

	return chosen, nil
}
