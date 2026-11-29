package adapter

import (
	"fmt"
	"maps"
	"slices"

	"github.com/dominikbraun/openlune/internal/client"
)

// Registry holds explicitly registered integrations. It does not detect clients
// or choose a default; contributor selection belongs to the application layer.
// A Registry is immutable after construction.
type Registry struct {
	adapters map[client.ID]Adapter
}

func NewRegistry(adapters ...Adapter) (*Registry, error) {
	r := &Registry{adapters: make(map[client.ID]Adapter, len(adapters))}

	for _, p := range adapters {
		if p == nil {
			return nil, fmt.Errorf("register adapter: nil implementation")
		}

		id := p.Client()

		if id == "" {
			return nil, fmt.Errorf("register adapter: client ID is required")
		}

		if _, exists := r.adapters[id]; exists {
			return nil, fmt.Errorf("register adapter: duplicate ID %q", id)
		}

		r.adapters[id] = p
	}

	return r, nil
}

func (r *Registry) Lookup(id client.ID) (Adapter, error) {
	if id == "" {
		return nil, fmt.Errorf("no client selected: specify --client")
	}

	p, ok := r.adapters[id]

	if !ok {
		return nil, fmt.Errorf("unknown client %q", id)
	}

	return p, nil
}

// Clients returns the registered client IDs in order for deterministic plans.
func (r *Registry) Clients() []client.ID {
	return slices.Sorted(maps.Keys(r.adapters))
}
