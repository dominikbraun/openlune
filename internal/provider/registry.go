package provider

import "fmt"

// Registry holds explicitly registered integrations. It does not detect clients
// or choose a default; contributor selection belongs to the application layer.
// A Registry is immutable after construction.
type Registry struct {
	providers map[ID]Provider
}

func NewRegistry(providers ...Provider) (*Registry, error) {
	r := &Registry{providers: make(map[ID]Provider, len(providers))}

	for _, p := range providers {
		if p == nil {
			return nil, fmt.Errorf("register provider: nil implementation")
		}

		definition := p.Definition()
		id := definition.Identity.Provider

		if id == "" || definition.Identity.AdapterVersion == "" {
			return nil, fmt.Errorf("register provider: provider ID and adapter version are required")
		}

		if _, exists := r.providers[id]; exists {
			return nil, fmt.Errorf("register provider: duplicate ID %q", id)
		}

		r.providers[id] = p
	}

	return r, nil
}

func (r *Registry) Lookup(id ID) (Provider, error) {
	if id == "" {
		return nil, fmt.Errorf("no provider selected: specify --provider; saved and interactive selection are not implemented yet")
	}

	p, ok := r.providers[id]

	if !ok {
		return nil, fmt.Errorf("unknown provider %q", id)
	}

	return p, nil
}
