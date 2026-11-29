// Package state provides contained local-state storage.
// State loss must never cause adoption of existing native artifacts.
package state

import (
	"context"

	"github.com/dominikbraun/openlune/internal/client"
)

// SelectionStore persists the checkout's client choice separately from shared
// inputs. Implementations may only modify OpenLune's private local selection
// state. LoadSelection returns an empty client when no choice exists. The
// manifest is never part of the choice: every command names its own.
type SelectionStore interface {
	LoadSelection(ctx context.Context, repositoryRoot string) (client.ID, error)
	SaveSelection(ctx context.Context, repositoryRoot string, chosen client.ID) error
}
