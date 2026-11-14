package adapter

import (
	"fmt"
	"slices"

	"github.com/dominikbraun/openlune/internal/spec"
)

// MapTools selects tools in catalog order. Each tool lists its full capability
// footprint, so a tool that grants an unrequested capability is rejected.
// Inputs stay unchanged; returned capability slices are independent copies.
func MapTools(requested []spec.Capability, catalog []Tool) ([]Tool, error) {
	for _, capability := range requested {
		supported := false

		for _, tool := range catalog {
			if slices.Contains(tool.Capabilities, capability) {
				supported = true
				break
			}
		}

		if !supported {
			return nil, fmt.Errorf("unsupported capability %q", capability)
		}
	}

	tools := make([]Tool, 0, len(catalog))

	for _, tool := range catalog {
		selected := false

		for _, capability := range tool.Capabilities {
			selected = selected || slices.Contains(requested, capability)
		}

		if !selected {
			continue
		}

		for _, capability := range tool.Capabilities {
			if !slices.Contains(requested, capability) {
				return nil, fmt.Errorf("native tool %q grants unrequested capability %q. Request its full capability set %v or choose another client", tool.Name, capability, tool.Capabilities)
			}
		}

		tool.Capabilities = slices.Clone(tool.Capabilities)
		tools = append(tools, tool)
	}

	return tools, nil
}
