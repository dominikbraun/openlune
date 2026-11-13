package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/dominikbraun/openlune/internal/spec"
)

func TestUnresolvedBindingActionsPreserveSavedLaunch(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	saved := launches{
		Version:        1,
		RepositoryRoot: root,
		Servers:        map[string]binding{"existing": {External: &ExternalLaunch{Command: "/bin/cat"}}},
	}

	content, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(root, ".openlune"), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, LaunchPath), content, 0600); err != nil {
		t.Fatal(err)
	}

	servers := map[string]spec.MCPServer{}

	for _, id := range []string{"existing", "fresh"} {
		servers[id] = spec.MCPServer{
			Name:      id,
			Transport: "stdio",
			Command:   "new-command",
			Install: &spec.MCPInstallation{Tools: []spec.MCPToolRequirement{
				{
					Tool:    "node",
					Version: "24",
				},
			}},
		}
	}

	if err := os.Mkdir(filepath.Join(root, "openlune"), 0700); err != nil {
		t.Fatal(err)
	}

	result, _, err := Prepare(context.Background(), root, "openlune/manifest.yaml", "/bin/cat", servers, Overrides{})
	if err != nil {
		t.Fatal(err)
	}

	for _, server := range result.Servers {
		want := "create"

		if server.ID == "existing" {
			want = "update"
		}

		if server.Status != Unresolved || server.ConfigurationAction != want {
			t.Fatalf("incorrect pending action: %#v", server)
		}
	}

	proposed, err := decodeLaunches(result.LaunchFile.Content, root, true)
	if err != nil {
		t.Fatal(err)
	}

	if proposed.Servers["existing"].External == nil || proposed.Servers["existing"].External.Command != "/bin/cat" {
		t.Fatal("pending replacement discarded saved binding")
	}
}
