package claudecode

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

// plainExpansion matches the ${...} form Claude Code expands in stdio entries.
var plainExpansion = regexp.MustCompile(`\$\{`)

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
		sharingLimit := ""

		switch server.Transport {
		case "stdio":
			// Claude Code does not filter by tools. The declared list still renders
			// so the entry stays shareable with Copilot, which enforces it.
			tools := server.Tools
			if tools == nil || slices.Contains(tools, "*") {
				tools = []string{"*"}
			}

			native["tools"] = tools

			if server.Launcher != nil {
				native["command"] = server.Launcher.Command
				native["args"] = server.Launcher.Arguments

				break
			}

			if err := adapter.CheckPlainStdio("Claude Code", server, plainExpansion, "${...}"); err != nil {
				return nil, fmt.Errorf("MCP server %s %w", id, err)
			}

			// Both clients sharing .mcp.json expand ${NAME} inside env values.
			native["command"] = server.Command
			native["args"] = append([]string{}, server.Arguments...)

			if environment := adapter.PlainEnvironment(server, func(variable string) string { return "${" + variable + "}" }); environment != nil {
				native["env"] = environment
			}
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
				sharingLimit = fmt.Sprintf("Claude Code rejects the tool list Copilot needs on HTTP MCP server %s; remove its tools restriction to set up both clients", id)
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
