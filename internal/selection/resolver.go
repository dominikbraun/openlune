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
	// Manifests, when set, is consulted only when no client is chosen: a
	// manifest that commits clients covers them without one.
	Manifests manifest.Loader
}

type Request struct {
	RepositoryRoot string
	ExplicitClient client.ID
	// ManifestPath applies to this command only; empty means the default path.
	ManifestPath string
	// ReadOnly resolves choices without prompting or saving. Verify uses it.
	ReadOnly bool
}

// Choice is the client and manifest one command works with.
type Choice struct {
	Client       client.ID
	ManifestPath string
}

// Resolve selects the explicit client over the saved one and the given manifest
// path over the default. Only the client is remembered: plan/apply save a new
// choice before executing the command, while ReadOnly requests never prompt or
// save. Reusing the saved client writes nothing.
// An explicit client can replace malformed metadata. Save still checks
// state-file paths. This does not confer ownership or approve an apply.
// Without an explicit or saved client, a manifest that commits clients yields
// an empty Client without prompting, and nothing is saved.
func (r Resolver) Resolve(ctx context.Context, req Request) (Choice, error) {
	if err := ctx.Err(); err != nil {
		return Choice{}, err
	}

	if req.RepositoryRoot == "" || r.Store == nil {
		return Choice{}, fmt.Errorf("resolve selection: repository root and selection store are required")
	}

	saved := client.ID("")
	if req.ExplicitClient == "" {
		var err error

		saved, err = r.Store.LoadSelection(ctx, req.RepositoryRoot)
		if err != nil {
			return Choice{}, fmt.Errorf("resolve saved selection: %w", err)
		}
	}

	chosen := Choice{
		Client:       saved,
		ManifestPath: req.ManifestPath,
	}
	if req.ExplicitClient != "" {
		chosen.Client = req.ExplicitClient
	}

	if chosen.ManifestPath == "" {
		chosen.ManifestPath = manifest.DefaultPath
	}

	manifestPath, err := manifest.NormalizePath(chosen.ManifestPath)
	if err != nil {
		return Choice{}, fmt.Errorf("select manifest %q: %w; use --manifest to choose another path", chosen.ManifestPath, err)
	}

	chosen.ManifestPath = manifestPath

	if chosen.Client == "" && r.Manifests != nil {
		// A manifest that does not load is reported before a client is asked
		// for: the choice may not be needed once it is fixed, and a saved one
		// would add a client nobody meant to set up.
		document, err := r.Manifests.Load(ctx, manifest.Request{
			RepositoryRoot: req.RepositoryRoot,
			Path:           manifestPath,
		})
		if err != nil {
			return Choice{}, err
		}

		if document.Committed() != nil {
			return chosen, nil
		}
	}

	if chosen.Client == "" {
		if r.Prompt == nil || req.ReadOnly {
			return Choice{}, fmt.Errorf("no client selected; pass --client copilot, claude-code, codex, antigravity or grok-build")
		}

		chosen.Client, err = r.Prompt(ctx, []client.ID{client.Copilot, client.ClaudeCode, client.Codex, client.Antigravity, client.GrokBuild})
		if err != nil {
			return Choice{}, fmt.Errorf("select client: %w", err)
		}
	}

	if !chosen.Client.Valid() {
		return Choice{}, fmt.Errorf("unknown client %q; use copilot, claude-code, codex, antigravity or grok-build", chosen.Client)
	}

	if err := ctx.Err(); err != nil {
		return Choice{}, err
	}

	if !req.ReadOnly && (req.ExplicitClient != "" || saved == "") {
		if err := r.Store.SaveSelection(ctx, req.RepositoryRoot, chosen.Client); err != nil {
			return Choice{}, fmt.Errorf("remember selection: %w", err)
		}
	}

	return chosen, nil
}
