package adapter

import (
	"fmt"
	"maps"
	"slices"

	"github.com/dominikbraun/openlune/internal/spec"
)

// MapTools resolves explicit capabilities through an adapter-owned table. Each
// tool must declare its full footprint. All grants must be requested, shared
// tools are emitted once, and toolOrder preserves the adapter's native ordering.
// Inputs are read-only and returned capability slices are independent copies.
func MapTools(requested []spec.Capability, capabilityTools map[spec.Capability][]Tool, toolOrder []string) ([]Tool, error) {
	mappedTools := make(map[string]Tool)

	for _, capability := range requested {
		tools, supported := capabilityTools[capability]

		if !supported || len(tools) == 0 {
			return nil, fmt.Errorf("unsupported capability %q", capability)
		}

		for _, tool := range tools {
			for _, grantedCapability := range tool.Capabilities {
				if !slices.Contains(requested, grantedCapability) {
					return nil, fmt.Errorf("native tool %q grants unrequested capability %q. Request its full capability set %v or choose another client", tool.Name, grantedCapability, tool.Capabilities)
				}
			}

			if previous, selected := mappedTools[tool.Name]; selected && !slices.Equal(previous.Capabilities, tool.Capabilities) {
				return nil, fmt.Errorf("inconsistent capability footprints for native tool %q", tool.Name)
			}

			mappedTools[tool.Name] = tool
		}
	}

	grantedTools := make([]Tool, 0, len(mappedTools))

	for _, name := range toolOrder {
		tool, selected := mappedTools[name]

		if !selected {
			continue
		}

		tool.Capabilities = slices.Clone(tool.Capabilities)
		grantedTools = append(grantedTools, tool)
		delete(mappedTools, name)
	}

	if len(mappedTools) != 0 {
		return nil, fmt.Errorf("mapped native tools %v are missing from the declared output order", slices.Sorted(maps.Keys(mappedTools)))
	}

	return grantedTools, nil
}
