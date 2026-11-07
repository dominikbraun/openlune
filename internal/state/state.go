// Package state defines access boundaries for repository-local choices and
// ownership. Persistence, locking, journal formats, and recovery are not yet
// implemented. State loss must never cause adoption of existing artifacts.
package state

import (
	"context"

	"github.com/dominikbraun/openlune/internal/provider"
	"github.com/dominikbraun/openlune/internal/spec"
)

// SelectionStore persists contributor choice separately from shared inputs.
// Implementations may only modify OpenLune's private local selection state.
type SelectionStore interface {
	LoadProvider(ctx context.Context, repositoryRoot string) (provider.ID, error)
	SaveProvider(ctx context.Context, repositoryRoot string, id provider.ID) error
}

// Ownership describes an already-managed whole-file artifact. These are
// in-memory types, not a settled on-disk format. A matching digest alone never
// establishes ownership. Shared-document entries need a separate contract.
type Ownership struct {
	Resource spec.Resource
	Path     string
	SHA256   [32]byte
}

// OwnershipReader is read-only. Mutation belongs to guarded application and
// must be coordinated with native writes, locking, and recovery records.
type OwnershipReader interface {
	ReadOwnership(ctx context.Context, repositoryRoot string) ([]Ownership, error)
}
