package adapter

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/spec"
)

// ComposeTools appends explicit native requests to portable grants, preserving
// their order and removing exact duplicates. Alias resolution belongs to the
// client. Inputs stay unchanged; the returned list is independently owned.
// An inherited selection cannot be combined with nonempty additions.
func ComposeTools(mapping CapabilityMapping, native []string) ([]string, error) {
	if mapping.Inherited {
		if len(native) != 0 {
			return nil, fmt.Errorf("nativeTools requires explicit capabilities: use capabilities: [] for native tools only; inheriting defaults plus additions cannot be represented")
		}

		return nil, nil
	}

	names := make([]string, 0, len(mapping.Granted)+len(native))

	for _, tool := range mapping.Granted {
		if !slices.Contains(names, tool.Name) {
			names = append(names, tool.Name)
		}
	}

	for index, name := range native {
		if err := spec.ValidateNativeName(name); err != nil {
			return nil, fmt.Errorf("nativeTools[%d]: %w", index, err)
		}

		if strings.TrimSpace(name) == "*" {
			return nil, fmt.Errorf("nativeTools[%d]: all-tool wildcard is outside explicit native-tool additions", index)
		}

		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	return names, nil
}

// InheritedMCPDeviation reports an agent that lists servers but inherits its
// tools: inherited tools include every server of the session, declared in the
// setup or not, and no client narrows them to a selection.
func InheritedMCPDeviation(agent spec.Agent) []string {
	if agent.Capabilities != nil || len(agent.MCP) == 0 {
		return nil
	}

	return []string{"This agent inherits its tools and can use every MCP server of the session, not only the listed ones."}
}
