package copilotcli

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

func (Adapter) AllowsJSONEntry(path, object, key string) bool {
	return path == ".mcp.json" && object == "mcpServers" && validMCPName(key)
}

// validMCPName follows Copilot's documented MCP naming rules. Copilot owns tool
// name sanitization and collision handling; OpenLune preserves the server name.
func validMCPName(name string) bool {
	return spec.ValidateNativeName(name) == nil && !strings.ContainsFunc(name, func(character rune) bool {
		return character < 0x20 || character == 0x7f || character == '}'
	})
}

func compileMCP(servers map[string]spec.MCPServer) ([]artifact.JSONEntry, error) {
	var entries []artifact.JSONEntry

	for _, id := range slices.Sorted(maps.Keys(servers)) {
		server := servers[id]
		if !validMCPName(server.Name) {
			return nil, fmt.Errorf("MCP server %s name: Copilot requires nonblank UTF-8 text without control characters or a closing brace", id)
		}

		tools := server.Tools
		if tools == nil {
			tools = []string{"*"}
		}

		native := map[string]any{
			"type":  server.Transport,
			"tools": tools,
		}

		switch server.Transport {
		case "stdio":
			if server.Launcher.Command == "" {
				return nil, fmt.Errorf("MCP server %s requires a prepared stdio launcher", id)
			}
			native["command"] = server.Launcher.Command
			native["args"] = server.Launcher.Arguments
		case "http":
			if server.URL == "" {
				return nil, fmt.Errorf("MCP server %s requires an HTTP url", id)
			}
			native["url"] = server.URL
		default:
			return nil, fmt.Errorf("MCP server %s: unsupported transport %q", id, server.Transport)
		}

		content, err := json.Marshal(native)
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
