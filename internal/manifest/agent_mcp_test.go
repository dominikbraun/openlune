package manifest_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
)

func TestAgentMCPReferences(t *testing.T) {
	for _, test := range []struct {
		name      string
		fields    string
		want      []string
		wantError string
	}{
		{
			name: "omitted",
		},
		{
			name:   "empty",
			fields: "    mcp: []\n",
			want:   []string{},
		},
		{
			name:   "declared",
			fields: "    mcp: [probe]\n",
			want:   []string{"probe"},
		},
		{
			name:      "undeclared",
			fields:    "    mcp: [probe, search]\n",
			wantError: `agents.reviewer.mcp[1]: unknown MCP server "search"`,
		},
		{
			name:      "native name is not an ID",
			fields:    "    mcp: [runtime-probe]\n",
			wantError: `agents.reviewer.mcp[0]: unknown MCP server "runtime-probe"`,
		},
		{
			name:      "duplicate",
			fields:    "    mcp: [probe, probe]\n",
			wantError: `agents.reviewer.mcp[1]: duplicate MCP server "probe"`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/agents/reviewer.md", "Review.\n")
			write(t, root, "openlune/manifest.yaml", reviewer+test.fields+"mcp:\n  probe:\n    name: runtime-probe\n    transport: stdio\n    command: python3\n")

			document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("error = %v, want %q", err, test.wantError)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			setup, err := document.Resolve(client.ClaudeCode)
			if err != nil || !reflect.DeepEqual(setup.Agents["reviewer"].MCP, test.want) {
				t.Fatalf("mcp = %#v, %v; want %#v", setup.Agents["reviewer"].MCP, err, test.want)
			}

			if len(test.want) != 0 {
				setup.Agents["reviewer"].MCP[0] = "changed"

				fresh, err := document.Resolve(client.ClaudeCode)
				if err != nil || !reflect.DeepEqual(fresh.Agents["reviewer"].MCP, test.want) {
					t.Fatal("resolved MCP references alias the manifest", err)
				}
			}
		})
	}
}
