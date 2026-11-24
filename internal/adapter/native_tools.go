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

// AgentMCPServers returns the native names of the servers an agent lists, in
// the declared order. An ID without a declared server is invalid input.
func AgentMCPServers(servers map[string]spec.MCPServer, ids []string) ([]string, error) {
	names := make([]string, 0, len(ids))

	for index, id := range ids {
		server, declared := servers[id]
		if !declared {
			return nil, fmt.Errorf("mcp[%d]: unknown MCP server %q", index, id)
		}

		names = append(names, server.Name)
	}

	return names, nil
}
