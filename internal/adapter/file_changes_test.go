package adapter_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilotcli"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestFileChangeTools(t *testing.T) {
	for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		id := implementation.Definition().Identity.Client
		t.Run(string(id), func(t *testing.T) {
			writeTools := []string{"edit"}
			allTools := []string{"read", "search", "edit"}

			if id == client.ClaudeCode {
				writeTools = []string{"Edit", "Write", "NotebookEdit"}
				allTools = []string{"Read", "Glob", "Grep", "Edit", "Write", "NotebookEdit"}
			}

			for _, test := range []struct {
				name      string
				requested []spec.Capability
				want      []string
			}{
				{
					name:      "write alone",
					requested: []spec.Capability{"files.write"},
					want:      writeTools,
				},
				{
					name:      "combined and duplicate",
					requested: []spec.Capability{"files.write", "files.search", "files.read", "files.find", "files.write"},
					want:      allTools,
				},
			} {
				t.Run(test.name, func(t *testing.T) {
					setup := spec.Setup{Agents: map[string]spec.Agent{
						"editor": {
							Name:         "editor",
							Description:  "Change files.",
							Instructions: spec.Source{Content: []byte("Make the requested change.\n")},
							Capabilities: test.requested,
						},
					}}
					result, err := implementation.Compile(setup)
					if err != nil {
						t.Fatal(err)
					}

					mapping := result.Agents["editor"].Capabilities
					var names []string

					for _, tool := range mapping.Granted {
						names = append(names, tool.Name)
						for _, capability := range tool.Capabilities {
							if !slices.Contains(test.requested, capability) {
								t.Fatalf("unrequested grant: %s", capability)
							}
						}
					}

					if !reflect.DeepEqual(names, test.want) || mapping.Inherited {
						t.Fatalf("tools = %v, want %v", names, test.want)
					}

					var profile struct {
						Tools []string
					}
					frontmatter := strings.SplitN(string(result.Files[0].Content), "---", 3)[1]
					if err := yaml.Unmarshal([]byte(frontmatter), &profile); err != nil {
						t.Fatal(err)
					}

					if !reflect.DeepEqual(profile.Tools, test.want) {
						t.Fatalf("rendered tools = %v", profile.Tools)
					}

					if !strings.Contains(strings.Join(mapping.Disclosures, " "), "Editing can reveal existing content") {
						t.Fatal("missing file-change limits")
					}

					repeated, err := implementation.Compile(setup)
					if err != nil || !reflect.DeepEqual(result, repeated) {
						t.Fatal("nondeterministic compilation", err)
					}
				})
			}

			_, err := implementation.Compile(spec.Setup{Agents: map[string]spec.Agent{
				"editor": {
					Name:         "editor",
					Description:  "Change files.",
					Capabilities: []spec.Capability{"files.write", "files.find"},
				},
			}})
			if id == client.CopilotCLI && (err == nil || !strings.Contains(err.Error(), "unrequested capability")) {
				t.Fatal("editing bypassed combined search check", err)
			}
			if id == client.ClaudeCode && err != nil {
				t.Fatal("independent find and write should work", err)
			}
		})
	}
}

func TestFileChangeManifestReplacement(t *testing.T) {
	for _, test := range []struct {
		name      string
		settings  string
		want      []spec.Capability
		wantError string
	}{
		{
			name: "shared",
			want: []spec.Capability{"files.write"},
		},
		{
			name:     "replacement",
			settings: "    clients:\n      copilot-cli:\n        capabilities: [files.read]\n",
			want:     []spec.Capability{"files.read"},
		},
		{
			name:     "empty replacement",
			settings: "    clients:\n      copilot-cli:\n        capabilities: []\n",
			want:     []spec.Capability{},
		},
		{
			name:     "null inherits shared",
			settings: "    clients:\n      copilot-cli:\n        capabilities: null\n",
			want:     []spec.Capability{"files.write"},
		},
		{
			name:      "duplicate in other client",
			settings:  "    clients:\n      claude-code:\n        capabilities: [files.write, files.write]\n",
			wantError: "duplicate capability",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			content := "version: \"0.1\"\nagents:\n  editor:\n    description: Change files.\n    instructions: editor.md\n    capabilities: [files.write]\n" + test.settings
			for name, data := range map[string]string{"manifest.yaml": content, "editor.md": "Make the requested change."} {
				if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}

			document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{
				RepositoryRoot: root,
				Path:           "manifest.yaml",
			})
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatal("missing validation error", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}

			for _, id := range []client.ID{client.CopilotCLI, client.ClaudeCode} {
				setup, err := document.Resolve(id)
				if err != nil {
					t.Fatal(err)
				}

				want := test.want
				if id == client.ClaudeCode {
					want = []spec.Capability{"files.write"}
				}

				if !reflect.DeepEqual(setup.Agents["editor"].Capabilities, want) {
					t.Fatalf("%s capabilities = %#v, want %#v", id, setup.Agents["editor"].Capabilities, want)
				}
			}
		})
	}
}
