package geminicli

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
	return path == ".gemini/settings.json" && object == "mcpServers" && spec.ValidateNativeName(key) == nil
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
			return nil, nil, fmt.Errorf("gemini-cli MCP server %q name: %w", id, err)
		}

		native := make(map[string]any)
		// Gemini treats includeTools as literal names, not glob selectors.
		// Omission exposes all; an empty array intentionally exposes no tools.
		if server.Tools != nil && !slices.Contains(server.Tools, "*") {
			native["includeTools"] = server.Tools
		}

		switch server.Transport {
		case "stdio":
			if server.Launcher.Command == "" {
				return nil, nil, fmt.Errorf("gemini-cli MCP server %q requires a prepared stdio launcher", id)
			}

			native["command"] = server.Launcher.Command
			native["args"] = server.Launcher.Arguments
		case "http":
			if server.URL == "" {
				return nil, nil, fmt.Errorf("gemini-cli MCP server %q requires an HTTP url", id)
			}

			native["httpUrl"] = server.URL
		default:
			return nil, nil, fmt.Errorf("gemini-cli MCP server %q: unsupported transport %q", id, server.Transport)
		}

		content, err := json.Marshal(native)
		if err != nil {
			return nil, nil, fmt.Errorf("gemini-cli MCP server %q: %w", id, err)
		}

		entries = append(entries, artifact.Entry{
			Resource: spec.Resource{
				Kind: spec.MCPKind,
				ID:   id,
			},
			Path:    ".gemini/settings.json",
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
