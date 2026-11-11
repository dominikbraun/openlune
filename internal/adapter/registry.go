package adapter

import (
	"fmt"
	"slices"
	"strings"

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

		definition := p.Definition()
		id := definition.Identity.Client

		if id == "" || definition.Identity.AdapterVersion == "" {
			return nil, fmt.Errorf("register adapter: client ID and adapter version are required")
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

// Definitions returns declarations in client-ID order for deterministic plans.
// Each implementation supplies independent slices through Definition.
func (r *Registry) Definitions() []Definition {
	definitions := make([]Definition, 0, len(r.adapters))

	for _, implementation := range r.adapters {
		definitions = append(definitions, implementation.Definition())
	}

	slices.SortFunc(definitions, func(left, right Definition) int {
		return strings.Compare(string(left.Identity.Client), string(right.Identity.Client))
	})

	return definitions
}
