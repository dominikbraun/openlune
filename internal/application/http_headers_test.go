package application_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
)

const headerManifest = `version: "0.1"
mcp:
  tracker:
    transport: http
    url: https://mcp.example.invalid/mcp
    headers:
      X-Workspace: acme
    headersFrom:
      Authorization: "Bearer ${env:TRACKER_TOKEN}"
`

func TestHTTPHeaderReferencesShareOneEntryBetweenCopilotAndClaudeCode(t *testing.T) {
	for _, first := range []client.ID{client.Copilot, client.ClaudeCode} {
		t.Run(string(first), func(t *testing.T) {
			// A set variable must never reach generated configuration.
			t.Setenv("TRACKER_TOKEN", "resolved-credential")

			root := t.TempDir()
			write(t, root, "openlune/manifest.yaml", []byte(headerManifest))
			service := application.Service{Planner: planner(t)}
			second := client.ClaudeCode
			if first == second {
				second = client.Copilot
			}

			if _, err := service.Apply(ctx, request(root, first)); err != nil {
				t.Fatal(err)
			}

			native := read(t, root, ".mcp.json")
			if !bytes.Contains(native, []byte(`"Authorization": "Bearer ${TRACKER_TOKEN}"`)) || !bytes.Contains(native, []byte(`"X-Workspace": "acme"`)) || bytes.Contains(native, []byte("resolved-credential")) {
				t.Fatalf("shared entry headers: %s", native)
			}

			if _, err := service.Apply(ctx, request(root, second)); err != nil || !bytes.Equal(native, read(t, root, ".mcp.json")) {
				t.Fatalf("second client did not share the header entry: %v", err)
			}

			for _, id := range []client.ID{first, second} {
				if result, err := service.Apply(ctx, request(root, id)); err != nil || result.Changed != 0 || result.OwnershipChanged {
					t.Fatalf("repeat apply for %s: %#v %v", id, result, err)
				}
			}

			// A client whose manifest references another variable needs different bytes.
			write(t, root, "openlune/other.yaml", []byte(strings.ReplaceAll(headerManifest, "TRACKER_TOKEN", "OTHER_TOKEN")))
			conflicting := request(root, second)
			conflicting.ManifestPath = "openlune/other.yaml"

			if _, err := service.Apply(ctx, conflicting); err == nil || !strings.Contains(err.Error(), ".mcp.json") {
				t.Fatalf("differing header reference was not a shared output conflict: %v", err)
			}
		})
	}
}
