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

func compileMCP(servers map[string]spec.MCPServer) ([]artifact.Entry, map[string]adapter.MCPCompilation, error) {
	var entries []artifact.Entry
	var compiled map[string]adapter.MCPCompilation
	if len(servers) != 0 {
		compiled = make(map[string]adapter.MCPCompilation, len(servers))
	}

	for _, id := range slices.Sorted(maps.Keys(servers)) {
		server := servers[id]
		if err := spec.ValidateNativeName(server.Name); err != nil {
			return nil, nil, fmt.Errorf("antigravity MCP server %q name: %w", id, err)
		}

		if server.Tools != nil && len(server.Tools) == 0 {
			return nil, nil, fmt.Errorf("antigravity MCP server %q tools: an empty native enabledTools allowlist exposes all server tools, so Antigravity cannot represent an explicit empty exposure; omit tools for client defaults or list the tools to expose", id)
		}

		native := make(map[string]any)
		// Native server exposure is independent of custom-agent tool access.
		if server.Tools != nil && !slices.Contains(server.Tools, "*") {
			native["enabledTools"] = server.Tools
		}

		switch server.Transport {
		case "stdio":
			if server.Launcher.Command == "" {
				return nil, nil, fmt.Errorf("antigravity MCP server %q requires a prepared stdio launcher", id)
			}

			native["command"] = server.Launcher.Command
			native["args"] = append([]string{}, server.Launcher.Arguments...)
		case "http":
			if server.URL == "" {
				return nil, nil, fmt.Errorf("antigravity MCP server %q requires an HTTP url", id)
			}

			native["serverUrl"] = server.URL
		default:
			return nil, nil, fmt.Errorf("antigravity MCP server %q: unsupported transport %q", id, server.Transport)
		}

		content, err := json.Marshal(native)
		if err != nil {
			return nil, nil, fmt.Errorf("antigravity MCP server %q: %w", id, err)
		}

		entries = append(entries, artifact.Entry{
			Resource: spec.Resource{
				Kind: spec.MCPKind,
				ID:   id,
			},
			Path:    mcpPath,
			Object:  "mcpServers",
			Key:     server.Name,
			Content: content,
		})
		compiled[id] = adapter.MCPCompilation{
			NativeName: server.Name,
			Tools:      slices.Clone(server.Tools),
			Inherited:  server.Tools == nil,
		}
	}

	return entries, compiled, nil
}
