package planning

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/antigravity"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/codex"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/adapter/grokbuild"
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

	writeCheckFixture(t, root)
	writeFile(t, root, "openlune/manifest.yaml", `version: "0.1"
instructions:
  project:
    source: instructions.md
agents:
  reviewer:
    description: Review changes for correctness and maintainability.
    instructions: agents/reviewer.md
    capabilities: [files.read, files.find, files.search]
    skills: [repository-notes]
    mcp: [runtime-probe]
skills:
  repository-notes:
    source: skills/repository-notes
mcp:
  runtime-probe:
    transport: stdio
    command: python3
    args: [openlune/probe.py]
    install:
      tools:
        - tool: python
          version: "3.13.9"
`, 0600)
	writeFile(t, root, "openlune/all-clients.yaml", `version: "0.1"
instructions:
  project:
    source: instructions.md
agents:
  reviewer:
    description: Review changes for correctness and maintainability.
    instructions: agents/reviewer.md
    clients:
      copilot:
        capabilities: [files.read, files.find, files.search]
      claude-code:
        capabilities: [files.read, files.find, files.search]
      antigravity:
        capabilities: [files.read, files.find, files.search]
skills:
  repository-notes:
    source: skills/repository-notes
`, 0600)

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
		"one-committed.yaml":  "[copilot, grok-build]",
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

	remembered := client.GrokBuild
	if err := (state.FileSelectionStore{}).SaveSelection(context.Background(), root, remembered); err != nil {
		t.Fatal(err)
	}

	registry, err := adapter.NewRegistry(copilot.Adapter{}, claudecode.Adapter{}, codex.Adapter{}, antigravity.Adapter{}, grokbuild.Adapter{})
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
				client.GrokBuild:   reviewer,
			},
		},
		{
			// Copilot enforces the list in the entry Claude Code cannot carry it in.
			manifest: "openlune/restricted.yaml",
			deviations: map[client.ID][]spec.Resource{
				client.ClaudeCode: {remote},
				client.GrokBuild:  {remote},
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
				client.GrokBuild:  {remote},
			},
			rejectedBy: map[client.ID]string{client.Copilot: "commit lists claude-code and copilot, which render .mcp.json#/mcpServers/remote differently for mcp remote: Claude Code rejects the tool list Copilot needs on HTTP MCP server remote; remove its tools restriction to set up both clients, or list only one of them"},
		},
		{
			manifest: "openlune/one-committed.yaml",
			deviations: map[client.ID][]spec.Resource{
				client.ClaudeCode: {remote},
				client.GrokBuild:  {remote},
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
			result, err := service.Check(context.Background(), CheckRequest{
				RepositoryRoot: root,
				ManifestPath:   test.manifest,
			})
			if test.loadError {
				if err == nil || result.Clients != nil {
					t.Fatalf("result=%v err=%v, want a load failure", result, err)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			var clients []client.ID

			for _, check := range result.Clients {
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

			if want := []client.ID{client.Antigravity, client.ClaudeCode, client.Codex, client.Copilot, client.GrokBuild}; !reflect.DeepEqual(clients, want) {
				t.Fatalf("clients = %v, want %v", clients, want)
			}
		})
	}

	if !reflect.DeepEqual(before, checkoutFiles(t, root)) {
		t.Fatal("check changed the checkout")
	}

	if saved, err := (state.FileSelectionStore{}).LoadSelection(context.Background(), root); err != nil || saved != remembered {
		t.Fatalf("remembered selection = %q, %v; want %q", saved, err, remembered)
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

// A committing manifest's check compares the listed clients' outputs in the
// working tree with what it renders, reading no ownership record, and names
// what its stdio servers declare that has no effect without OpenLune.
func TestCheckComparesCommittedOutputs(t *testing.T) {
	committed := `version: "0.1"
commit: [claude-code, codex]
instructions:
  project:
    source: instructions.md
skills:
  repository-notes:
    source: skills/repository-notes
mcp:
  probe:
    transport: stdio
    command: python3
    args: [openlune/probe.py]
    envFrom:
      PROBE_TOKEN: secret:probe-token
    install:
      tools:
        - tool: python
          version: "3.13.9"
    initialize:
      command: python3
      args: [openlune/probe.py, --init]
  plain:
    transport: stdio
    command: plain-mcp
`
	registry, err := adapter.NewRegistry(copilot.Adapter{}, claudecode.Adapter{}, codex.Adapter{}, antigravity.Adapter{}, grokbuild.Adapter{})
	if err != nil {
		t.Fatal(err)
	}

	service := Service{
		Loader:   manifest.FileLoader{},
		Registry: registry,
	}
	write := func(t *testing.T, root, name, content string) {
		t.Helper()

		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	// checkout holds exactly what the listed clients render, as a clone of
	// the committing repository does, and no records of this checkout.
	checkout := func(t *testing.T) string {
		t.Helper()
		root := t.TempDir()

		writeCheckFixture(t, root)

		write(t, root, "openlune/committed.yaml", committed)
		write(t, root, "openlune/local.yaml", strings.Replace(committed, "commit: [claude-code, codex]\n", "", 1))

		plan, err := service.Plan(context.Background(), Request{
			RepositoryRoot: root,
			ManifestPath:   "openlune/committed.yaml",
		})
		if err != nil {
			t.Fatal(err)
		}

		for _, change := range plan.Changes {
			if change.File.Path == OwnershipPath {
				continue
			}

			write(t, root, change.File.Path, string(change.After.Content))

			mode := os.FileMode(0600)
			if change.After.Executable != nil && *change.After.Executable {
				mode = 0700
			}

			if err := os.Chmod(filepath.Join(root, change.File.Path), mode); err != nil {
				t.Fatal(err)
			}
		}

		// Check must not read the checkout's ownership.
		write(t, root, OwnershipPath, "not a record\n")

		return root
	}

	instructions := spec.Resource{
		Kind: spec.InstructionsKind,
		ID:   "project",
	}
	probe := spec.Resource{
		Kind: spec.MCPKind,
		ID:   "probe",
	}
	notes := spec.Resource{
		Kind: spec.SkillKind,
		ID:   "repository-notes",
	}

	for _, test := range []struct {
		name     string
		manifest string
		change   func(t *testing.T, root string)
		stale    map[client.ID][]StaleOutput
		windows  bool
	}{
		{
			name:     "up to date",
			manifest: "openlune/committed.yaml",
		},
		{
			name:     "differing file",
			manifest: "openlune/committed.yaml",
			change:   func(t *testing.T, root string) { write(t, root, "CLAUDE.md", "edited by hand\n") },
			stale: map[client.ID][]StaleOutput{client.ClaudeCode: {{
				Resource: instructions,
				Path:     "CLAUDE.md",
			}}},
		},
		{
			name:     "missing file",
			manifest: "openlune/committed.yaml",
			change: func(t *testing.T, root string) {
				if err := os.Remove(filepath.Join(root, "AGENTS.md")); err != nil {
					t.Fatal(err)
				}
			},
			stale: map[client.ID][]StaleOutput{client.Codex: {{
				Resource: instructions,
				Path:     "AGENTS.md",
				Missing:  true,
			}}},
		},
		{
			name:     "skill file that lost its owner-execute bit",
			manifest: "openlune/committed.yaml",
			change: func(t *testing.T, root string) {
				if err := os.Chmod(filepath.Join(root, ".claude/skills/repository-notes/scripts/status.sh"), 0600); err != nil {
					t.Fatal(err)
				}
			},
			stale: map[client.ID][]StaleOutput{client.ClaudeCode: {{
				Resource: notes,
				Path:     ".claude/skills/repository-notes/scripts/status.sh",
			}}},
			windows: true,
		},
		{
			name:     "unrelated shared-document entry",
			manifest: "openlune/committed.yaml",
			change: func(t *testing.T, root string) {
				write(t, root, ".mcp.json", sharedDocument(t, root, ".mcp.json", "probe", false))
			},
		},
		{
			name:     "differing entry beside an unrelated entry",
			manifest: "openlune/committed.yaml",
			change: func(t *testing.T, root string) {
				write(t, root, ".mcp.json", sharedDocument(t, root, ".mcp.json", "probe", true))
			},
			stale: map[client.ID][]StaleOutput{client.ClaudeCode: {{
				Resource:   probe,
				Path:       ".mcp.json",
				NativeName: "probe",
			}}},
		},
		{
			name:     "missing shared document",
			manifest: "openlune/committed.yaml",
			change: func(t *testing.T, root string) {
				if err := os.Remove(filepath.Join(root, ".codex/config.toml")); err != nil {
					t.Fatal(err)
				}
			},
			stale: map[client.ID][]StaleOutput{client.Codex: {
				{
					Resource: spec.Resource{
						Kind: spec.MCPKind,
						ID:   "plain",
					},
					Path:       ".codex/config.toml",
					NativeName: "plain",
					Missing:    true,
				},
				{
					Resource:   probe,
					Path:       ".codex/config.toml",
					NativeName: "probe",
					Missing:    true,
				},
			}},
		},
		{
			name:     "unreadable shared document",
			manifest: "openlune/committed.yaml",
			change:   func(t *testing.T, root string) { write(t, root, ".mcp.json", "{\n") },
			stale: map[client.ID][]StaleOutput{client.ClaudeCode: {{
				Path:       ".mcp.json",
				Unreadable: errUnreadable,
			}}},
		},
		{
			// Without commit, check reads the manifest and its sources only.
			name:     "no commit",
			manifest: "openlune/local.yaml",
			change: func(t *testing.T, root string) {
				write(t, root, "CLAUDE.md", "edited by hand\n")

				if err := os.Remove(filepath.Join(root, "AGENTS.md")); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.windows && runtime.GOOS == "windows" {
				t.Skip("Windows has no owner-execute bit")
			}

			root := checkout(t)

			if test.change != nil {
				test.change(t, root)
			}

			before := checkoutFiles(t, root)
			result, err := service.Check(context.Background(), CheckRequest{
				RepositoryRoot: root,
				ManifestPath:   test.manifest,
			})
			if err != nil {
				t.Fatal(err)
			}

			for _, check := range result.Clients {
				if check.Err != nil {
					t.Errorf("%s: %v", check.Client, check.Err)
				}

				for index, output := range check.Stale {
					if output.Unreadable != nil {
						check.Stale[index].Unreadable = errUnreadable
					}
				}

				// Clients the manifest does not list are never compared.
				if !reflect.DeepEqual(check.Stale, test.stale[check.Client]) {
					t.Errorf("%s: stale %+v, want %+v", check.Client, check.Stale, test.stale[check.Client])
				}
			}

			var want []string
			if test.manifest == "openlune/committed.yaml" {
				want = []string{"MCP server probe: install.tools, the secret: source of envFrom.PROBE_TOKEN and initialize have no effect without OpenLune; contributors bring the command and set the variables it reads."}
			}

			if !reflect.DeepEqual(result.Notices, want) {
				t.Errorf("notices = %q, want %q", result.Notices, want)
			}

			if !reflect.DeepEqual(before, checkoutFiles(t, root)) {
				t.Fatal("check changed the checkout")
			}
		})
	}
}

// errUnreadable stands in for the parse error of an unreadable output.
var errUnreadable = errors.New("unreadable")

// sharedDocument adds an unrelated server to a JSON MCP document and, when
// edit is set, changes the named server's command.
func sharedDocument(t *testing.T, root, name, server string, edit bool) string {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}

	var document map[string]map[string]map[string]any
	if err := json.Unmarshal(content, &document); err != nil {
		t.Fatal(err)
	}

	document["mcpServers"]["unrelated"] = map[string]any{"command": "unrelated-mcp"}

	if edit {
		document["mcpServers"][server]["command"] = "edited-mcp"
	}

	content, err = json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}

func writeFile(t *testing.T, root, name, content string, mode os.FileMode) {
	t.Helper()

	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func writeCheckFixture(t *testing.T, root string) {
	t.Helper()

	writeFile(t, root, "openlune/instructions.md", "# Project guidance\n\nKeep changes focused.\n", 0600)
	writeFile(t, root, "openlune/agents/reviewer.md", "# Reviewer\n\nReview changes without editing files.\n", 0600)
	writeFile(t, root, "openlune/agents/researcher.md", "Research using web tools.\n", 0600)
	writeFile(t, root, "openlune/skills/repository-notes/SKILL.md", "---\nname: repository-notes\ndescription: Summarize repository changes.\n---\n# Repository notes\n\nSummarize changes.\n", 0600)
	writeFile(t, root, "openlune/skills/repository-notes/references/checklist.md", "# Handoff checklist\n\n- State what changed.\n", 0600)
	writeFile(t, root, "openlune/skills/repository-notes/scripts/status.sh", "#!/bin/sh\nset -eu\ngit status --short\n", 0700)
}
