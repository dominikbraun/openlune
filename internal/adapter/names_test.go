package adapter_test

import (
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"

	"go.yaml.in/yaml/v3"
)

func TestAgentNamesAreIndependentOfOutputPaths(t *testing.T) {
	for _, implementation := range []adapter.Adapter{copilot.Adapter{}, claudecode.Adapter{}} {
		id := implementation.Client()
		for _, name := range []string{"Security Auditor", "Review_v2.0", "../Display/Name", strings.Repeat("界", 256), "-Reviewer", "Review: code", strings.Repeat("a", 257)} {
			t.Run(string(id)+"/"+name, func(t *testing.T) {
				setup := spec.Setup{Agents: map[string]spec.Agent{"stable-id": {
					Name:         name,
					Description:  "Review.",
					Instructions: spec.Source{Content: []byte("\ufeff\n---\r\nmodel: literal prompt text\r\n---\r\nReview.\r\n")},
				}}}
				compilation, err := implementation.Compile(setup)
				invalid := id == client.ClaudeCode && (strings.HasPrefix(name, "-") || strings.ContainsRune(name, ':') || len([]rune(name)) > 256)

				if (err != nil) != invalid {
					t.Fatalf("name %q: %v", name, err)
				}

				if invalid {
					return
				}

				path := ".github/agents/stable-id.agent.md"
				if id == client.ClaudeCode {
					path = ".claude/agents/stable-id.md"
				}

				file := compilation.Files[0]
				frontmatter, _, found := strings.Cut(strings.TrimPrefix(string(file.Content), "---\n"), "---\n\n")
				var metadata struct{ Name string }
				if !found || yaml.Unmarshal([]byte(frontmatter), &metadata) != nil || metadata.Name != name {
					t.Fatalf("native name changed: %s", file.Content)
				}

				if file.Path != path || !implementation.AllowsNativePath(path) || !strings.HasSuffix(string(file.Content), string(setup.Agents["stable-id"].Instructions.Content)) {
					t.Fatalf("name affected output path or prompt: %#v", file)
				}
			})
		}
	}
}

func TestMCPNamesFollowClientRules(t *testing.T) {
	for _, implementation := range []adapter.Adapter{copilot.Adapter{}, claudecode.Adapter{}} {
		id := implementation.Client()
		for _, test := range []struct {
			name    string
			copilot bool
			claude  bool
		}{
			{
				name:    "My_Server-2",
				copilot: true,
				claude:  true,
			},
			{
				name:    strings.Repeat("Server_", 30),
				copilot: true,
				claude:  true,
			},
			{
				name:    "My Server / 工具.v2",
				copilot: true,
				claude:  true,
			},
			{name: ""},
			{
				name:   "server}",
				claude: true,
			},
			{
				name:   "server\n",
				claude: true,
			},
			{
				name:   "server\x7f",
				claude: true,
			},
			{name: "server\x00"},
		} {
			t.Run(string(id)+"/"+test.name, func(t *testing.T) {
				allowed := test.copilot
				if id == client.ClaudeCode {
					allowed = test.claude
				}

				compilation, err := implementation.Compile(spec.Setup{MCP: map[string]spec.MCPServer{"stable-id": {
					Name:      test.name,
					Transport: "stdio",
					Launcher:  &spec.MCPLauncher{Command: "/openlune"},
				}}})
				// Claude Code has no MCP naming rule of its own; the manifest
				// rejects blank and NUL names before compilation.
				entries := implementation.(adapter.JSONAdapter)
				if (err == nil) != (allowed || id == client.ClaudeCode) || entries.AllowsJSONEntry(".mcp.json", "mcpServers", test.name) != allowed {
					t.Fatalf("name %q: allowed=%v error=%v", test.name, allowed, err)
				}

				if allowed && compilation.Entries[0].Key != test.name {
					t.Fatal("native server name was rewritten")
				}
			})
		}
	}
}
