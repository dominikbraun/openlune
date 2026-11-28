package copilot

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

// plainExpansion matches the forms Copilot expands in stdio entries: ${...}
// and the bare $NAME form Copilot CLI documents for its configuration values.
var plainExpansion = regexp.MustCompile(`\$[{A-Za-z_]`)

func (Adapter) AllowsJSONEntry(path, object, key string) bool {
	return (path == ".mcp.json" || path == ".github/mcp.json") && object == "mcpServers" && validMCPName(key)
}

// validMCPName follows Copilot's documented MCP naming rules. Copilot owns tool
// name sanitization and collision handling; OpenLune preserves the server name.
func validMCPName(name string) bool {
	return spec.ValidateNativeName(name) == nil && !strings.ContainsFunc(name, func(character rune) bool {
		return character < 0x20 || character == 0x7f || character == '}'
	})
}

func compileMCP(servers map[string]spec.MCPServer) ([]artifact.Entry, error) {
	var entries []artifact.Entry

	for _, id := range slices.Sorted(maps.Keys(servers)) {
		server := servers[id]
		if !validMCPName(server.Name) {
			return nil, fmt.Errorf("MCP server %s name: Copilot requires nonblank UTF-8 text without control characters or a closing brace", id)
		}

		unrestricted := server.Tools == nil || slices.Contains(server.Tools, "*")
		native := map[string]any{"type": server.Transport}

		switch server.Transport {
		case "stdio":
			native["tools"] = server.Tools
			if unrestricted {
				native["tools"] = []string{"*"}
			}

			if server.Launcher != nil {
				native["command"] = server.Launcher.Command
				native["args"] = server.Launcher.Arguments

				break
			}

			if err := adapter.CheckPlainStdio("Copilot", server, plainExpansion, "${...} and $NAME"); err != nil {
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
			native["url"] = server.URL

			// Copilot exposes every tool when tools is omitted. Claude Code skips an
			// HTTP server whose tools are a list of names, so an unrestricted entry
			// omits them to stay shareable; a restriction still renders.
			if !unrestricted {
				native["tools"] = server.Tools
			}

			// Both clients sharing .mcp.json expand ${NAME} inside header strings.
			if headers := adapter.NativeHeaders(server, func(variable string) string { return "${" + variable + "}" }); headers != nil {
				native["headers"] = headers
			}
		default:
			return nil, fmt.Errorf("MCP server %s: unsupported transport %q", id, server.Transport)
		}

		content, err := json.Marshal(native)
		if err != nil {
			return nil, fmt.Errorf("MCP server %s: %w", id, err)
		}

		// JetBrains Copilot CLI sessions document .github/mcp.json. CLI gives
		// same-name root entries precedence, so both paths expose one server:
		// https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-mcp-servers#adding-per-repository-mcp-servers
		for _, destination := range []string{".mcp.json", ".github/mcp.json"} {
			entries = append(entries, artifact.Entry{
				Resource: spec.Resource{
					Kind: spec.MCPKind,
					ID:   id,
				},
				Path:    destination,
				Object:  "mcpServers",
				Key:     server.Name,
				Content: content,
			})
		}
	}

	return entries, nil
}
