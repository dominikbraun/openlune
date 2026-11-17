package adapter_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestMCPNativeEntriesAndExposure(t *testing.T) {
	for _, transport := range []string{"stdio", "http"} {
		for _, implementation := range []adapter.Adapter{copilot.Adapter{}, claudecode.Adapter{}} {
			t.Run(transport+"/"+string(implementation.Definition().Identity.Client), func(t *testing.T) {
				setup := spec.Setup{MCP: map[string]spec.MCPServer{"stable-id": {
					Name:      "native-name",
					Transport: transport,
					Command:   "unrendered-server",
					Arguments: []string{"${literal-server-argument}"},
					Launcher: spec.MCPLauncher{
						Command:   "/openlune",
						Arguments: []string{"mcp", "run", "--root", "/repo", "--server", "stable-id"},
					},
				}}}
				if transport == "http" {
					setup.MCP["stable-id"] = spec.MCPServer{
						Name:      "native-name",
						Transport: "http",
						URL:       "${MCP_ORIGIN}/mcp?mode=read",
					}
				}

				compiled, err := implementation.Compile(setup)
				entryCount := 1
				if implementation.Definition().Identity.Client == client.Copilot {
					entryCount = 2
				}
				if err != nil || len(compiled.Files) != 0 || len(compiled.Entries) != entryCount {
					t.Fatalf("compile MCP: %#v %v", compiled, err)
				}

				entry := compiled.Entries[0]
				if entryCount == 2 && (compiled.Entries[1].Path != ".github/mcp.json" || !bytes.Equal(entry.Content, compiled.Entries[1].Content)) {
					t.Fatal("Copilot surfaces received different server configuration")
				}
				if entry.Resource.ID != "stable-id" || entry.Resource.Kind != spec.MCPKind || entry.Key != "native-name" || entry.Path != ".mcp.json" || entry.Object != "mcpServers" || bytes.Contains(entry.Content, []byte("unrendered-server")) || bytes.Contains(entry.Content, []byte("${literal")) {
					t.Fatalf("incorrect native MCP identity or launch: %#v", entry)
				}

				var native struct {
					Type    string   `json:"type"`
					Command string   `json:"command"`
					Args    []string `json:"args"`
					Tools   []string `json:"tools"`
					URL     string   `json:"url"`
				}
				if err := json.Unmarshal(entry.Content, &native); err != nil {
					t.Fatal(err)
				}

				if transport == "stdio" {
					if native.Command != "/openlune" || len(native.Args) != 6 || native.URL != "" {
						t.Fatalf("native launcher: %#v", native)
					}
				} else {
					var fields map[string]json.RawMessage
					if err := json.Unmarshal(entry.Content, &fields); err != nil || len(fields) != 3 || native.URL != setup.MCP["stable-id"].URL {
						t.Fatalf("HTTP entry must contain only type, url and tools: %s %v", entry.Content, err)
					}
				}

				copilot := implementation.Definition().Identity.Client == client.Copilot
				if native.Type != transport || len(native.Tools) != 1 || native.Tools[0] != "*" {
					t.Fatalf("omitted exposure did not inherit all tools: %#v", native)
				}

				server := setup.MCP["stable-id"]
				server.Tools = []string{"*"}
				setup.MCP["stable-id"] = server
				all, err := implementation.Compile(setup)
				if err != nil || !bytes.Equal(all.Entries[0].Content, entry.Content) {
					t.Fatalf("explicit all-tool exposure differs from inherited exposure: %#v %v", all, err)
				}

				if exposure := all.MCP["stable-id"]; exposure.Inherited || len(exposure.Tools) != 1 || exposure.Tools[0] != "*" {
					t.Fatalf("explicit all-tool intent was lost: %#v", exposure)
				}

				for _, tools := range [][]string{{"one", "*"}, {"*", "*"}} {
					server.Tools = tools
					setup.MCP["stable-id"] = server
					wildcard, err := implementation.Compile(setup)
					if err != nil || !bytes.Equal(wildcard.Entries[0].Content, entry.Content) {
						t.Fatalf("all-tool wildcard semantics changed: %#v %v", wildcard, err)
					}
				}

				server.Tools = []string{"one"}
				setup.MCP["stable-id"] = server
				explicit, err := implementation.Compile(setup)
				if copilot {
					if err != nil || !bytes.Contains(explicit.Entries[0].Content, []byte(`"tools":["one"]`)) {
						t.Fatalf("explicit exposure: %#v %v", explicit, err)
					}
				} else if err == nil || !strings.Contains(err.Error(), "no supported per-server exposure") {
					t.Fatalf("Claude silently broadened explicit exposure: %v", err)
				}

				server.Tools = []string{}
				setup.MCP["stable-id"] = server
				empty, err := implementation.Compile(setup)
				if copilot {
					if err != nil || !bytes.Contains(empty.Entries[0].Content, []byte(`"tools":[]`)) {
						t.Fatalf("empty exposure was lost: %#v %v", empty, err)
					}

					exposure := empty.MCP["stable-id"]
					if exposure.Inherited || exposure.Tools == nil || len(exposure.Tools) != 0 {
						t.Fatalf("empty exposure inherited tools: %#v", exposure)
					}
				} else if err == nil || !strings.Contains(err.Error(), "no supported per-server exposure") {
					t.Fatalf("Claude silently broadened empty exposure: %v", err)
				}
			})
		}
	}
}

func TestClaudeRejectsRestrictedExposureLists(t *testing.T) {
	for _, tools := range [][]string{{}, {"one"}, {" * "}} {
		result, err := (claudecode.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{
			"server": {
				Name:      "server",
				Transport: "stdio",
				Launcher:  spec.MCPLauncher{Command: "/openlune"},
				Tools:     tools,
			},
		}})
		if err == nil || !strings.Contains(err.Error(), "no supported per-server exposure") || len(result.Entries) != 0 {
			t.Fatalf("unsupported exposure %v returned native entries: %#v %v", tools, result, err)
		}
	}
}
