package grokbuild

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

const mcpPath = ".cursor/mcp.json"

// plainExpansion matches the ${...} forms Grok Build expands in stdio entries,
// such as ${env:NAME} and ${workspaceFolder}.
var plainExpansion = regexp.MustCompile(`\$\{`)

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
		exposure := adapter.MCPCompilation{
			NativeName: server.Name,
			Tools:      slices.Clone(server.Tools),
			Inherited:  server.Tools == nil,
		}

		if server.Tools != nil && !slices.Contains(server.Tools, "*") {
			exposure.Tools = []string{"*"}
			result.Deviate(spec.MCPKind, id, "Grok Build cannot limit this server's tools; every tool the server advertises is exposed.")
		}

		native := make(map[string]any)
		switch server.Transport {
		case "stdio":
			native["type"] = "stdio"

			if server.Launcher != nil {
				native["command"] = server.Launcher.Command
				native["args"] = server.Launcher.Arguments

				break
			}

			if err := adapter.CheckPlainStdio("Grok Build", server, plainExpansion, "${...}"); err != nil {
				return fmt.Errorf("grok-build MCP server %q %w", id, err)
			}

			native["command"] = server.Command
			native["args"] = append([]string{}, server.Arguments...)

			if environment := adapter.PlainEnvironment(server, func(variable string) string { return "${env:" + variable + "}" }); environment != nil {
				native["env"] = environment
			}

			exposure.Disclosures = adapter.PlainEnvironmentDisclosures("Grok Build", adapter.PlainVariables(server))
		case "http":
			native["url"] = server.URL

			if headers := adapter.NativeHeaders(server, func(variable string) string { return "${env:" + variable + "}" }); headers != nil {
				native["headers"] = headers
			}

			exposure.Disclosures = adapter.HeaderEnvironmentDisclosures("Grok Build", server.HeadersFrom)
		default:
			return fmt.Errorf("grok-build MCP server %q: unsupported transport %q", id, server.Transport)
		}

		content, err := json.Marshal(native)
		if err != nil {
			return fmt.Errorf("grok-build MCP server %q: %w", id, err)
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
