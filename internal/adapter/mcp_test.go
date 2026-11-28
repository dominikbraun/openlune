package adapter_test

import (
	"bytes"
	"encoding/json"
	"reflect"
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
			t.Run(transport+"/"+string(implementation.Definition().Client), func(t *testing.T) {
				setup := spec.Setup{MCP: map[string]spec.MCPServer{"stable-id": {
					Name:      "native-name",
					Transport: transport,
					Command:   "unrendered-server",
					Arguments: []string{"${literal-server-argument}"},
					Launcher: &spec.MCPLauncher{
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
				if implementation.Definition().Client == client.Copilot {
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
					// Claude Code skips an HTTP server whose tools are a list of names.
					// Both clients expose every tool of an entry without one.
					var fields map[string]json.RawMessage
					if err := json.Unmarshal(entry.Content, &fields); err != nil || len(fields) != 2 || native.URL != setup.MCP["stable-id"].URL {
						t.Fatalf("HTTP entry must contain only type and url: %s %v", entry.Content, err)
					}
				}

				copilot := implementation.Definition().Client == client.Copilot
				if native.Type != transport || (transport == "stdio") != reflect.DeepEqual(native.Tools, []string{"*"}) {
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

				// Claude Code does not filter by tools and names the unrestricted
				// exposure. Its stdio entry renders the list Copilot enforces, so the
				// two stay shareable; its HTTP entry cannot carry one.
				restricted := func(content []byte, tools string) bool {
					if copilot || transport == "stdio" {
						return bytes.Contains(content, []byte(`"tools":`+tools))
					}

					return bytes.Equal(content, entry.Content)
				}

				server.Tools = []string{"one"}
				setup.MCP["stable-id"] = server
				explicit, err := implementation.Compile(setup)
				if err != nil || !restricted(explicit.Entries[0].Content, `["one"]`) || copilot != (explicit.Deviations == nil) {
					t.Fatalf("explicit exposure: %#v %v", explicit, err)
				}

				server.Tools = []string{}
				setup.MCP["stable-id"] = server
				empty, err := implementation.Compile(setup)
				if err != nil || !restricted(empty.Entries[0].Content, `[]`) || copilot != (empty.Deviations == nil) {
					t.Fatalf("empty exposure was lost: %#v %v", empty, err)
				}

				exposed := []string{}
				if !copilot {
					exposed = []string{"*"}
				}

				if exposure := empty.MCP["stable-id"]; exposure.Inherited || !reflect.DeepEqual(exposure.Tools, exposed) {
					t.Fatalf("review does not show the effective exposure: %#v", exposure)
				}
			})
		}
	}
}
