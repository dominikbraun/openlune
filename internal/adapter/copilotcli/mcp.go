package copilotcli

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

func (Adapter) AllowsJSONEntry(path, object, key string) bool {
	return path == ".mcp.json" && object == "mcpServers" && len(key) <= 64 && nativeNamePattern.MatchString(key)
}

func compileMCP(servers map[string]spec.MCPServer) ([]artifact.JSONEntry, error) {
	var entries []artifact.JSONEntry

	for _, id := range slices.Sorted(maps.Keys(servers)) {
		server := servers[id]
		if server.Transport != "stdio" || server.Launcher.Command == "" {
			return nil, fmt.Errorf("MCP server %s requires stdio and a prepared launcher", id)
		}

		tools := server.Tools
		if tools == nil {
			tools = []string{"*"}
		} else if len(tools) == 0 {
			return nil, fmt.Errorf("MCP server %s: explicit empty exposure is not runtime-qualified for Copilot CLI", id)
		}

		content, err := json.Marshal(struct {
			Type    string   `json:"type"`
			Command string   `json:"command"`
			Args    []string `json:"args"`
			Tools   []string `json:"tools"`
		}{
			Type:    "local",
			Command: server.Launcher.Command,
			Args:    server.Launcher.Arguments,
			Tools:   tools,
		})
		if err != nil {
			return nil, fmt.Errorf("MCP server %s: %w", id, err)
		}

		entries = append(entries, artifact.JSONEntry{
			Resource: spec.Resource{
				Kind: spec.MCPKind,
				ID:   id,
			},
			Path:    ".mcp.json",
			Object:  "mcpServers",
			Key:     server.Name,
			Content: content,
		})
	}

	return entries, nil
}
