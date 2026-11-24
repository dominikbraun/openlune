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

// InheritedMCPDeviation names the servers an agent reaches beyond its mcp list
// when it inherits its tools: inherited tools include every server, and no
// client narrows them to a selection. It is empty when the agent lists every
// declared server.
func InheritedMCPDeviation(agent spec.Agent, servers map[string]spec.MCPServer) []string {
	if agent.Capabilities != nil || len(agent.MCP) == 0 {
		return nil
	}

	for id := range servers {
		if !slices.Contains(agent.MCP, id) {
			return []string{"This agent inherits its tools and can use every MCP server, not only the listed ones."}
		}
	}

	return nil
}
