package adapter

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/spec"
)

// MapTools selects tools in catalog order. Each tool lists its full capability
// footprint; only tools whose entire footprint was requested are selected.
// Every requested capability must be covered by a selected tool.
// Inputs stay unchanged; returned capability slices are independent copies.
func MapTools(requested []spec.Capability, catalog []Tool) ([]Tool, error) {
	tools := make([]Tool, 0, len(catalog))

	for _, tool := range catalog {
		selected := len(tool.Capabilities) != 0

		for _, capability := range tool.Capabilities {
			selected = selected && slices.Contains(requested, capability)
		}

		if !selected {
			continue
		}

		tool.Capabilities = slices.Clone(tool.Capabilities)
		tools = append(tools, tool)
	}

	for _, capability := range requested {
		if slices.ContainsFunc(tools, func(tool Tool) bool {
			return slices.Contains(tool.Capabilities, capability)
		}) {
			continue
		}

		var alternatives []string

		for _, tool := range catalog {
			if slices.Contains(tool.Capabilities, capability) {
				alternatives = append(alternatives, fmt.Sprintf("native tool %q requires %v", tool.Name, tool.Capabilities))
			}
		}

		if len(alternatives) == 0 {
			return nil, fmt.Errorf("unsupported capability %q", capability)
		}

		return nil, fmt.Errorf("capability %q requires unrequested capabilities: %s. Request a full capability set or choose another client", capability, strings.Join(alternatives, "; "))
	}

	return tools, nil
}
