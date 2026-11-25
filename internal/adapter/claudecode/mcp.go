package claudecode

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

func (Adapter) AllowsJSONEntry(path, object, key string) bool {
	return path == ".mcp.json" && object == "mcpServers" && spec.ValidateNativeName(key) == nil
}

func compileMCP(servers map[string]spec.MCPServer) ([]artifact.Entry, error) {
	var entries []artifact.Entry

	for _, id := range slices.Sorted(maps.Keys(servers)) {
		server := servers[id]
		if err := spec.ValidateNativeName(server.Name); err != nil {
			return nil, fmt.Errorf("MCP server %s name: %w", id, err)
		}

		native := map[string]any{"type": server.Transport}
		var sharingLimit *artifact.SharingLimit

		switch server.Transport {
		case "stdio":
			if server.Launcher.Command == "" {
				return nil, fmt.Errorf("MCP server %s requires a prepared stdio launcher", id)
			}

			// Claude Code does not filter by tools. The declared list still renders
			// so the entry stays shareable with Copilot, which enforces it.
			tools := server.Tools
			if tools == nil || slices.Contains(tools, "*") {
				tools = []string{"*"}
			}

			native["tools"] = tools
			native["command"] = server.Launcher.Command
			native["args"] = server.Launcher.Arguments
		case "http":
			if server.URL == "" {
				return nil, fmt.Errorf("MCP server %s requires an HTTP url", id)
			}

			// Claude Code skips an HTTP server whose tools are a list of names, so
			// none render. An entry Copilot restricts therefore cannot be shared.
			native["url"] = server.URL

			// Both clients sharing .mcp.json expand ${NAME} inside header strings.
			if headers := adapter.NativeHeaders(server, func(variable string) string { return "${" + variable + "}" }); headers != nil {
				native["headers"] = headers
			}

			if server.Tools != nil && !slices.Contains(server.Tools, "*") {
				restricted := maps.Clone(native)
				restricted["tools"] = server.Tools

				content, err := json.Marshal(restricted)
				if err != nil {
					return nil, fmt.Errorf("MCP server %s: %w", id, err)
				}

				sharingLimit = &artifact.SharingLimit{
					Content: content,
					Reason:  fmt.Sprintf("Claude Code skips an HTTP server entry that lists tool names, so it cannot share the entry Copilot restricts for MCP server %s. Remove the server's tools restriction, or apply Claude Code with --manifest naming a manifest without the server; the checkout remembers that manifest, so name the original again with --manifest when applying Copilot", id),
				}
			}
		default:
			return nil, fmt.Errorf("MCP server %s: unsupported transport %q", id, server.Transport)
		}

		content, err := json.Marshal(native)
		if err != nil {
			return nil, fmt.Errorf("MCP server %s: %w", id, err)
		}

		entries = append(entries, artifact.Entry{
			Resource: spec.Resource{
				Kind: spec.MCPKind,
				ID:   id,
			},
			Path:         ".mcp.json",
			Object:       "mcpServers",
			Key:          server.Name,
			Content:      content,
			SharingLimit: sharingLimit,
		})
	}

	return entries, nil
}
