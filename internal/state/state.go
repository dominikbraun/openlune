// Package state provides contained local-state storage.
// State loss must never cause adoption of existing native artifacts.
package state

import (
	"context"

	"github.com/dominikbraun/openlune/internal/client"
)

// SelectionStore persists contributor choice separately from shared inputs.
// Implementations may only modify OpenLune's private local selection state.
// LoadClient returns an empty ID without an error when no choice exists.
type SelectionStore interface {
	LoadClient(ctx context.Context, repositoryRoot string) (client.ID, error)
	SaveClient(ctx context.Context, repositoryRoot string, id client.ID) error
}
