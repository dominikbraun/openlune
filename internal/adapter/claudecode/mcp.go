package claudecode

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

func (Adapter) AllowsJSONEntry(path, object, key string) bool {
	return path == ".mcp.json" && object == "mcpServers" && spec.ValidateNativeName(key) == nil
}

func compileMCP(servers map[string]spec.MCPServer) ([]artifact.JSONEntry, error) {
	var entries []artifact.JSONEntry

	for _, id := range slices.Sorted(maps.Keys(servers)) {
		server := servers[id]
		if err := spec.ValidateNativeName(server.Name); err != nil {
			return nil, fmt.Errorf("MCP server %s name: %w", id, err)
		}

		if server.Transport != "stdio" || server.Launcher.Command == "" {
			return nil, fmt.Errorf("MCP server %s requires stdio and a prepared launcher", id)
		}

		if server.Tools != nil && !slices.Equal(server.Tools, []string{"*"}) {
			return nil, fmt.Errorf("MCP server %s: Claude Code has no supported per-server exposure allowlist; omit tools or use [\"*\"] to expose all server tools", id)
		}

		content, err := json.Marshal(struct {
			Type    string   `json:"type"`
			Command string   `json:"command"`
			Args    []string `json:"args"`
			Tools   []string `json:"tools"`
		}{
			Type:    "stdio",
			Command: server.Launcher.Command,
			Args:    server.Launcher.Arguments,
			Tools:   []string{"*"},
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
