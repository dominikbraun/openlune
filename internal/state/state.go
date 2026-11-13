// Package state provides contained local-state storage.
// State loss must never cause adoption of existing native artifacts.
package state

import (
	"context"

	"github.com/dominikbraun/openlune/internal/client"
)

// Selection contains the checkout's client and manifest choices. An empty value
// means no saved choice. A legacy selection has a client but no manifest path;
// the selection resolver supplies the default path in that case.
type Selection struct {
	Client       client.ID
	ManifestPath string
}

// SelectionStore persists contributor choices separately from shared inputs.
// Implementations may only modify OpenLune's private local selection state.
// LoadSelection returns an empty value when no choice exists. The resolver owns
// manifest path validation; storing a choice does not authorize file access.
type SelectionStore interface {
	LoadSelection(ctx context.Context, repositoryRoot string) (Selection, error)
	SaveSelection(ctx context.Context, repositoryRoot string, chosen Selection) error
}
