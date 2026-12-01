package application_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/verification"
)

func TestNativeMCPSettingsPreserveUnrelatedValuesAndReuse(t *testing.T) {
	for _, test := range []struct {
		client client.ID
		path   string
	}{
		{
			client: client.Antigravity,
			path:   ".agents/mcp_config.json",
		},
		{
			client: client.GrokBuild,
			path:   ".cursor/mcp.json",
		},
	} {
		t.Run(string(test.client), func(t *testing.T) {
			const original = "\xef\xbb\xbf{\n // Local preference\n /* Keep unrelated values */\n \"custom\": {\"large\": 9007199254740993,},\n \"mcpServers\": {\"unrelated\": {\"command\": \"keep\",},},\n}\n// final comment"
			root := t.TempDir()
			write(t, root, "openlune/manifest.yaml", []byte(httpManifest))
			write(t, root, test.path, []byte(original))
			planner := planner(t)
			service := application.Service{Planner: planner}

			before := treeSnapshot(t, root)
			plan(t, planner, root, test.client)

			if !sameSnapshot(before, treeSnapshot(t, root)) {
				t.Fatal("plan changed native commented settings")
			}

			if result, err := service.Apply(ctx, request(root, test.client)); err != nil || result.Changed != 1 {
				t.Fatalf("apply native settings: %#v, %v", result, err)
			}

			native := read(t, root, test.path)
			if !bytes.Contains(native, []byte("9007199254740993")) || !bytes.Contains(native, []byte(`"command": "keep"`)) || !bytes.Contains(native, []byte("https://mcp.example.invalid/mcp")) {
				t.Fatalf("native settings lost unrelated values: %s", native)
			}

			// Reintroduce supported native syntax around the owned entry; unchanged apply
			// must leave those contributor-authored bytes intact.
			commented := append([]byte("\xef\xbb\xbf// keep this comment\n/* Keep this block comment too. */\n"), bytes.Replace(native, []byte("\n}"), []byte(",\n}"), 1)...)
			write(t, root, test.path, commented)
			before = treeSnapshot(t, root)
			if result, err := service.Apply(ctx, request(root, test.client)); err != nil || result != (application.Result{}) {
				t.Fatalf("unchanged commented settings: %#v, %v", result, err)
			}

			verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
				RepositoryRoot: root,
				Client:         test.client,
			})
			if err != nil || len(verified.Findings) != 0 || !sameSnapshot(before, treeSnapshot(t, root)) {
				t.Fatalf("verify changed or rejected native syntax: %#v, %v", verified, err)
			}

			write(t, root, "openlune/manifest.yaml", []byte(strings.Replace(httpManifest, ".invalid/mcp", ".invalid/updated", 1)))
			if result, err := service.Apply(ctx, request(root, test.client)); err != nil || result.Changed != 1 {
				t.Fatalf("update native settings: %#v, %v", result, err)
			}

			if native = read(t, root, test.path); !json.Valid(native) || !bytes.Contains(native, []byte("9007199254740993")) || !bytes.Contains(native, []byte("/updated")) {
				t.Fatalf("updated settings lost unrelated values: %s", native)
			}
		})
	}
}

func TestNativeMCPSettingsRejectAmbiguousOrUnsupportedJSON(t *testing.T) {
	for _, test := range []struct {
		name    string
		client  client.ID
		path    string
		content string
		want    string
	}{
		{
			name:    "Antigravity duplicate keys",
			client:  client.Antigravity,
			path:    ".agents/mcp_config.json",
			content: `{"mcpServers": {}, /* duplicate */ "mcpServers": {}}`,
			want:    "duplicate JSON member",
		},
		{
			name:    "Copilot strict JSON",
			client:  client.Copilot,
			path:    ".mcp.json",
			content: "// Native extension syntax\n{\"mcpServers\": {}}",
			want:    "read shared JSON",
		},
		{
			name:    "Grok Build duplicate keys",
			client:  client.GrokBuild,
			path:    ".cursor/mcp.json",
			content: `{"mcpServers": {}, /* duplicate */ "mcpServers": {},}`,
			want:    "duplicate JSON member",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/manifest.yaml", []byte(httpManifest))
			write(t, root, test.path, []byte(test.content))
			service := application.Service{Planner: planner(t)}
			before := treeSnapshot(t, root)
			if _, err := service.Apply(ctx, request(root, test.client)); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("ambiguous or unsupported settings accepted: %v", err)
			}

			if !sameSnapshot(before, treeSnapshot(t, root)) {
				t.Fatal("rejected settings changed files")
			}
		})
	}
}
