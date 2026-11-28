package antigravity

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

const mcpPath = ".agents/mcp_config.json"

func (Adapter) AllowsJSONEntry(path, object, key string) bool {
	return path == mcpPath && object == "mcpServers" && spec.ValidateNativeName(key) == nil
}

func (Adapter) AllowsJSONC(path string) bool {
	return path == mcpPath
}

func compileMCP(servers map[string]spec.MCPServer, result *adapter.Compilation) error {
	if len(servers) != 0 {
		result.MCP = make(map[string]adapter.MCPCompilation, len(servers))
	}

	for _, id := range slices.Sorted(maps.Keys(servers)) {
		server := servers[id]
		if err := spec.ValidateNativeName(server.Name); err != nil {
			return fmt.Errorf("antigravity MCP server %q name: %w", id, err)
		}

		exposure := adapter.MCPCompilation{
			NativeName: server.Name,
			Tools:      slices.Clone(server.Tools),
			Inherited:  server.Tools == nil,
		}
		native := make(map[string]any)

		// Native server exposure is independent of custom-agent tool access.
		// An empty native allowlist exposes all tools, so it is never rendered.
		if server.Tools != nil && len(server.Tools) == 0 {
			exposure.Tools = []string{"*"}
			result.Deviate(spec.MCPKind, id, "Antigravity cannot expose this server without tools; every tool the server advertises is exposed.")
		} else if server.Tools != nil && !slices.Contains(server.Tools, "*") {
			native["enabledTools"] = server.Tools
		}

		switch server.Transport {
		case "stdio":
			if server.Launcher != nil {
				native["command"] = server.Launcher.Command
				native["args"] = append([]string{}, server.Launcher.Arguments...)

				break
			}

			// Antigravity passes entry text literally and documents no
			// reference to its own environment.
			native["command"] = server.Command
			native["args"] = append([]string{}, server.Arguments...)

			if len(server.Environment) != 0 {
				native["env"] = server.Environment
			}

			for _, target := range slices.Sorted(maps.Keys(server.EnvironmentFrom)) {
				result.Deviate(spec.MCPKind, id, fmt.Sprintf("Antigravity cannot pass the %s variable from its environment to the server; it is omitted and the server starts without it.", target))
			}
		case "http":
			if server.URL == "" {
				return fmt.Errorf("antigravity MCP server %q requires an HTTP url", id)
			}

			native["serverUrl"] = server.URL

			if len(server.Headers) != 0 {
				native["headers"] = server.Headers
			}

			// Antigravity documents literal headers only; environment
			// interpolation in workspace configuration is not established.
			for _, header := range slices.Sorted(maps.Keys(server.HeadersFrom)) {
				result.Deviate(spec.MCPKind, id, fmt.Sprintf("Antigravity cannot read the %s header from the environment; the header is omitted and the server will likely refuse requests.", header))
			}
		default:
			return fmt.Errorf("antigravity MCP server %q: unsupported transport %q", id, server.Transport)
		}

		content, err := json.Marshal(native)
		if err != nil {
			return fmt.Errorf("antigravity MCP server %q: %w", id, err)
		}

		result.Entries = append(result.Entries, artifact.Entry{
			Resource: spec.Resource{
				Kind: spec.MCPKind,
				ID:   id,
			},
			Path:    mcpPath,
			Object:  "mcpServers",
			Key:     server.Name,
			Content: content,
		})
		result.MCP[id] = exposure
	}

	return nil
}
