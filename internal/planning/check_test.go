package planning

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/antigravity"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/codex"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/adapter/cursor"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

// Check reports every client's outcome from the manifest alone, and leaves the
// checkout, including its remembered client, as it found it.
func TestCheckReportsEveryClientWithoutChangingTheCheckout(t *testing.T) {
	root := t.TempDir()
	// A managed stdio server must not need an installation or a command on PATH.
	t.Setenv("PATH", "")

	if err := os.CopyFS(filepath.Join(root, "openlune"), os.DirFS("../../example/openlune")); err != nil {
		t.Fatal(err)
	}

	rejected := `version: "0.1"
agents:
  researcher:
    description: Research using the selected client's web tool.
    instructions: agents/researcher.md
    clients:
      copilot:
        nativeTools: [web]
`
	if err := os.WriteFile(filepath.Join(root, "openlune/rejected.yaml"), []byte(rejected), 0600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "openlune/malformed.yaml"), []byte("version: [\n"), 0600); err != nil {
		t.Fatal(err)
	}

	restricted := `version: "0.1"
mcp:
  remote:
    transport: http
    url: https://mcp.example.invalid/mcp
    tools: [lookup]
`
	if err := os.WriteFile(filepath.Join(root, "openlune/restricted.yaml"), []byte(restricted), 0600); err != nil {
		t.Fatal(err)
	}

	// Committed files can hold only one rendering; a pair that is not both
	// listed keeps the passing note.
	for name, listed := range map[string]string{
		"both-committed.yaml": "[claude-code, copilot]",
		"one-committed.yaml":  "[copilot, cursor]",
	} {
		if err := os.WriteFile(filepath.Join(root, "openlune", name), []byte(restricted+"commit: "+listed+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	// A committing repository's plain stdio entries carry the declared text,
	// which Copilot would expand, and read variables only some clients can.
	// Claude Code and Copilot render the same entry, so both can be listed.
	stdio := `version: "0.1"
commit: [claude-code, copilot]
mcp:
  tracker:
    transport: stdio
    command: tracker-mcp
    envFrom:
      TRACKER_TOKEN: env:OTHER_TOKEN
`
	expanding := "    args: [$HOME]\n"
	for name, content := range map[string]string{
		"launched-stdio.yaml":  strings.Replace(stdio, "commit: [claude-code, copilot]\n", "", 1) + expanding,
		"committed-stdio.yaml": stdio,
		"expanding-stdio.yaml": stdio + expanding,
	} {
		if err := os.WriteFile(filepath.Join(root, "openlune", name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	// An unmanaged file at a client's output path would stop plan and apply.
	if err := os.WriteFile(filepath.Join(root, "CLAUDE.md"), []byte("unmanaged\n"), 0600); err != nil {
		t.Fatal(err)
	}

	remembered := state.Selection{
		Client:       client.Cursor,
		ManifestPath: "openlune/instructions-only.yaml",
	}
	if err := (state.FileSelectionStore{}).SaveSelection(context.Background(), root, remembered); err != nil {
		t.Fatal(err)
	}

	registry, err := adapter.NewRegistry(copilot.Adapter{}, claudecode.Adapter{}, codex.Adapter{}, antigravity.Adapter{}, cursor.Adapter{})
	if err != nil {
		t.Fatal(err)
	}

	service := Service{
		Loader:   manifest.FileLoader{},
		Registry: registry,
	}
	before := checkoutFiles(t, root)
	reviewer := []spec.Resource{{
		Kind: spec.AgentKind,
		ID:   "reviewer",
	}}

	remote := spec.Resource{
		Kind: spec.MCPKind,
		ID:   "remote",
	}
	tracker := []spec.Resource{{
		Kind: spec.MCPKind,
		ID:   "tracker",
	}}

	for _, test := range []struct {
		manifest   string
		deviations map[client.ID][]spec.Resource
		conflicts  map[client.ID][]SharedConflict
		rejectedBy map[client.ID]string
		loadError  bool
	}{
		{manifest: "openlune/all-clients.yaml"},
		{
			// The default manifest also declares a managed stdio MCP server,
			// which the reviewer selects.
			manifest: "",
			deviations: map[client.ID][]spec.Resource{
				client.Antigravity: reviewer,
				client.Codex:       reviewer,
				client.Cursor:      reviewer,
			},
		},
		{
			// Copilot enforces the list in the entry Claude Code cannot carry it in.
			manifest: "openlune/restricted.yaml",
			deviations: map[client.ID][]spec.Resource{
				client.ClaudeCode: {remote},
				client.Cursor:     {remote},
			},
			conflicts: map[client.ID][]SharedConflict{
				client.ClaudeCode: {{
					Client:   client.Copilot,
					Resource: remote,
				}},
				client.Copilot: {{
					Client:   client.ClaudeCode,
					Resource: remote,
				}},
			},
		},
		{
			manifest: "openlune/both-committed.yaml",
			deviations: map[client.ID][]spec.Resource{
				client.ClaudeCode: {remote},
				client.Cursor:     {remote},
			},
			rejectedBy: map[client.ID]string{client.Copilot: "commit lists claude-code and copilot, which render .mcp.json#/mcpServers/remote differently for mcp remote: Claude Code rejects the tool list Copilot needs on HTTP MCP server remote; remove its tools restriction to set up both clients, or list only one of them"},
		},
		{
			manifest: "openlune/one-committed.yaml",
			deviations: map[client.ID][]spec.Resource{
				client.ClaudeCode: {remote},
				client.Cursor:     {remote},
			},
			conflicts: map[client.ID][]SharedConflict{
				client.ClaudeCode: {{
					Client:   client.Copilot,
					Resource: remote,
				}},
				client.Copilot: {{
					Client:   client.ClaudeCode,
					Resource: remote,
				}},
			},
		},
		{manifest: "openlune/launched-stdio.yaml"},
		{
			manifest: "openlune/committed-stdio.yaml",
			deviations: map[client.ID][]spec.Resource{
				client.Antigravity: tracker,
				client.Codex:       tracker,
			},
		},
		{
			manifest: "openlune/expanding-stdio.yaml",
			deviations: map[client.ID][]spec.Resource{
				client.Antigravity: tracker,
				client.Codex:       tracker,
			},
			rejectedBy: map[client.ID]string{client.Copilot: "MCP server tracker args[0]: Copilot expands"},
		},
		{
			manifest:   "openlune/rejected.yaml",
			rejectedBy: map[client.ID]string{client.Copilot: "nativeTools requires explicit capabilities"},
		},
		{
			manifest:  "openlune/missing.yaml",
			loadError: true,
		},
		{
			manifest:  "openlune/malformed.yaml",
			loadError: true,
		},
	} {
		t.Run(test.manifest, func(t *testing.T) {
			checks, err := service.Check(context.Background(), CheckRequest{
				RepositoryRoot: root,
				ManifestPath:   test.manifest,
			})
			if test.loadError {
				if err == nil || checks != nil {
					t.Fatalf("checks=%v err=%v, want a load failure", checks, err)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			var clients []client.ID

			for _, check := range checks {
				clients = append(clients, check.Client)
				var deviating []spec.Resource

				for _, deviation := range check.Deviations {
					if deviation.Message == "" {
						t.Errorf("%s: deviation on %v has no outcome", check.Client, deviation.Resource)
					}

					deviating = append(deviating, deviation.Resource)
				}

				if !reflect.DeepEqual(deviating, test.deviations[check.Client]) {
					t.Errorf("%s: deviations on %v, want %v", check.Client, deviating, test.deviations[check.Client])
				}

				if !reflect.DeepEqual(check.Conflicts, test.conflicts[check.Client]) {
					t.Errorf("%s: conflicts %v, want %v", check.Client, check.Conflicts, test.conflicts[check.Client])
				}

				want, rejects := test.rejectedBy[check.Client]
				if rejects != (check.Err != nil) || rejects && !strings.Contains(check.Err.Error(), want) {
					t.Errorf("%s: err=%v, want rejection %q", check.Client, check.Err, want)
				}
			}

			if want := []client.ID{client.Antigravity, client.ClaudeCode, client.Codex, client.Copilot, client.Cursor}; !reflect.DeepEqual(clients, want) {
				t.Fatalf("clients = %v, want %v", clients, want)
			}
		})
	}

	if !reflect.DeepEqual(before, checkoutFiles(t, root)) {
		t.Fatal("check changed the checkout")
	}

	if saved, err := (state.FileSelectionStore{}).LoadSelection(context.Background(), root); err != nil || saved != remembered {
		t.Fatalf("remembered selection = %+v, %v; want %+v", saved, err, remembered)
	}
}

func checkoutFiles(t *testing.T, root string) map[string]string {
	t.Helper()

	files := make(map[string]string)

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		content, err := os.ReadFile(path)
		files[path] = string(content)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}
