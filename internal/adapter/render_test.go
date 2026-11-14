package adapter_test

import (
	"bytes"
	"context"
	"reflect"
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

func TestOfflineRenderers(t *testing.T) {
	document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{
		RepositoryRoot: "../../examples",
		Path:           "openlune/instructions-and-agents.yaml",
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		id := implementation.Definition().Identity.Client
		t.Run(string(id), func(t *testing.T) {
			setup, err := document.Resolve(id)
			if err != nil {
				t.Fatal(err)
			}

			compilation, err := implementation.Compile(setup)
			if err != nil {
				t.Fatal(err)
			}

			repeated, err := implementation.Compile(setup)
			if err != nil || !reflect.DeepEqual(compilation, repeated) {
				t.Fatal("compilation is nondeterministic", err)
			}

			if len(compilation.Files) != 2 || len(compilation.Disclosures) == 0 {
				t.Fatal("missing artifacts/disclosures or false runtime qualification")
			}

			for _, evidence := range implementation.Definition().Compatibility {
				for _, resource := range evidence.Resources {
					if resource == spec.AgentKind || resource == spec.InstructionsKind {
						t.Fatal("MCP checks cannot qualify instructions or agents")
					}
				}
			}

			if compilation.Identity != implementation.Definition().Identity {
				t.Fatal("compilation identity differs from adapter definition")
			}

			instructionPath, agentPath := ".github/copilot-instructions.md", ".github/agents/reviewer.agent.md"
			reference, otherClient := "Copilot CLI 1.0.107", "Claude Code"

			if id == client.ClaudeCode {
				instructionPath, agentPath = "CLAUDE.md", ".claude/agents/reviewer.md"
				reference, otherClient = "Claude Code 2.1.318", "Copilot CLI"
			}

			if compilation.Files[0].Path != instructionPath || compilation.Files[1].Path != agentPath {
				t.Fatal("adapter changed native output locations")
			}

			if !strings.Contains(compilation.Disclosures[0], reference) || strings.Contains(strings.Join(compilation.Disclosures, "\n"), otherClient) {
				t.Fatal("adapter disclosures contain another client's compatibility reference")
			}

			if !bytes.Equal(compilation.Files[0].Content, setup.Instructions.Source.Content) {
				t.Fatal("project instructions changed")
			}

			native := string(compilation.Files[1].Content)
			frontmatter, body, ok := strings.Cut(strings.TrimPrefix(native, "---\n"), "---\n\n")

			if !ok || body != string(setup.Agents["reviewer"].Instructions.Content) {
				t.Fatal("agent prompt bytes changed")
			}

			var metadata struct {
				Name        string   `yaml:"name"`
				Description string   `yaml:"description"`
				Tools       []string `yaml:"tools"`
			}

			if err := yaml.Unmarshal([]byte(frontmatter), &metadata); err != nil {
				t.Fatal(err)
			}

			tools := []string{"read", "search"}

			if id == client.ClaudeCode {
				tools = []string{"Read", "Glob", "Grep"}
			}

			if !reflect.DeepEqual(metadata.Tools, tools) || metadata.Name != "reviewer" || metadata.Description != setup.Agents["reviewer"].Description {
				t.Fatalf("unexpected metadata: %#v", metadata)
			}

			agentCompilation := compilation.Agents["reviewer"]

			if agentCompilation.Capabilities.Inherited || !agentCompilation.Model.Inherited || !agentCompilation.Effort.Inherited {
				t.Fatal("incorrect inheritance metadata")
			}

			// Outputs cannot mutate source bytes or later compilations.
			compilation.Files[0].Content[0] = '!'
			compilation.Agents["reviewer"].Capabilities.Requested[0] = "changed"
			compilation.Agents["reviewer"].Capabilities.Granted[0].Capabilities[0] = "changed"
			fresh, err := implementation.Compile(setup)
			if err != nil || !reflect.DeepEqual(fresh, repeated) {
				t.Fatal("compiler aliases inputs")
			}
		})
	}
}

func TestAgentTemplatePreservesNativeBytes(t *testing.T) {
	const description = "Review \"quotes\".\n---\ntools: [execute]\t<&>\u2028{{.Name}}"
	const header = "---\nname: \"reviewer\"\n" +
		`description: "Review \"quotes\".\n---\ntools: [execute]\t\u003c\u0026\u003e\u2028{{.Name}}"` + "\n"

	for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		t.Run(string(implementation.Definition().Identity.Client), func(t *testing.T) {
			tools := "tools: [\"read\",\"search\"]\n"

			if implementation.Definition().Identity.Client == client.ClaudeCode {
				tools = "tools: [\"Read\",\"Glob\",\"Grep\"]\n"
			}

			for _, test := range []struct {
				name         string
				capabilities []spec.Capability
				tools        string
			}{
				{name: "inherited tools"},
				{
					name:         "explicit tools",
					capabilities: []spec.Capability{"files.read", "files.find", "files.search"},
					tools:        tools,
				},
			} {
				t.Run(test.name, func(t *testing.T) {
					for _, body := range []string{
						"No trailing newline",
						"\ufeffBody with BOM\r\n\r\n",
						"  Leading and trailing whitespace  \n\n",
						"{{.Name}} {{template \"missing\"}} ${HOME} <tag>&\n---\n",
					} {
						setup := spec.Setup{
							Instructions: &spec.Instructions{Source: spec.Source{Content: []byte(body)}},
							Agents: map[string]spec.Agent{"reviewer": {
								Name:         "reviewer",
								Description:  description,
								Capabilities: test.capabilities,
								Instructions: spec.Source{Content: []byte(body)},
							}},
						}
						compilation, err := implementation.Compile(setup)
						if err != nil {
							t.Fatal(err)
						}

						if len(compilation.Files) != 2 || string(compilation.Files[0].Content) != body {
							t.Fatal("project instruction bytes changed")
						}

						want := header + test.tools + "---\n\n" + body

						if got := string(compilation.Files[1].Content); got != want {
							t.Fatalf("native profile bytes changed:\n got: %q\nwant: %q", got, want)
						}
					}
				})
			}
		})
	}
}

func TestAdapterCapabilityOrderAndDeduplication(t *testing.T) {
	for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		t.Run(string(implementation.Definition().Identity.Client), func(t *testing.T) {
			agent := spec.Agent{
				Name:         "reviewer",
				Description:  "Review.",
				Instructions: spec.Source{Content: []byte("body\n")},
				Capabilities: []spec.Capability{"files.read", "files.find", "files.search"},
			}
			setup := spec.Setup{Agents: map[string]spec.Agent{"reviewer": agent}}
			baseline, err := implementation.Compile(setup)
			if err != nil {
				t.Fatal(err)
			}

			for _, requested := range [][]spec.Capability{
				{"files.search", "files.find", "files.read"},
				{"files.find", "files.read", "files.search"},
				{"files.search", "files.read", "files.find", "files.find"},
			} {
				agent.Capabilities = requested
				setup.Agents["reviewer"] = agent
				compilation, err := implementation.Compile(setup)
				if err != nil {
					t.Fatal(err)
				}

				if !bytes.Equal(compilation.Files[0].Content, baseline.Files[0].Content) || !reflect.DeepEqual(compilation.Agents["reviewer"].Capabilities.Granted, baseline.Agents["reviewer"].Capabilities.Granted) {
					t.Fatal("request order or shared tools changed native ordering or duplicated grants", requested)
				}

				if !reflect.DeepEqual(compilation.Agents["reviewer"].Capabilities.Requested, requested) {
					t.Fatal("mapping changed the declared request order")
				}
			}
		})
	}
}

func TestCopilotAgentEmptyAndInheritedTools(t *testing.T) {
	for _, test := range []struct {
		name         string
		capabilities []spec.Capability
	}{
		{name: "inherited"},
		{
			name:         "empty",
			capabilities: []spec.Capability{},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			compilation, err := (copilotcli.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"reviewer": {
				Name:         "reviewer",
				Description:  "Review.",
				Instructions: spec.Source{Content: []byte("Review this.\n")},
				Capabilities: test.capabilities,
			}}})
			if err != nil {
				t.Fatal(err)
			}

			frontmatter, _, _ := strings.Cut(strings.TrimPrefix(string(compilation.Files[0].Content), "---\n"), "---\n\n")
			var metadata struct {
				Tools []string `yaml:"tools"`
			}
			if err := yaml.Unmarshal([]byte(frontmatter), &metadata); err != nil {
				t.Fatal(err)
			}

			inherited := test.capabilities == nil
			mapping := compilation.Agents["reviewer"].Capabilities
			if mapping.Inherited != inherited || !reflect.DeepEqual(mapping.Requested, test.capabilities) || len(mapping.Granted) != 0 {
				t.Fatalf("incorrect tool mapping: %#v", mapping)
			}

			if inherited {
				if metadata.Tools != nil || strings.Contains(frontmatter, "tools:") {
					t.Fatal("inherited tools became an explicit restriction")
				}
			} else if metadata.Tools == nil || len(metadata.Tools) != 0 || !strings.Contains(frontmatter, "tools: []") {
				t.Fatalf("empty tools were lost: %s", frontmatter)
			}
		})
	}
}

func TestAdapterNativePathBoundaries(t *testing.T) {
	for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		id := implementation.Definition().Identity.Client
		t.Run(string(id), func(t *testing.T) {
			directory, suffix, instructions := ".github/agents/", ".agent.md", ".github/copilot-instructions.md"
			otherInstructions, otherAgent := "CLAUDE.md", ".claude/agents/reviewer.md"

			if id == client.ClaudeCode {
				directory, suffix, instructions = ".claude/agents/", ".md", "CLAUDE.md"
				otherInstructions, otherAgent = ".github/copilot-instructions.md", ".github/agents/reviewer.agent.md"
			}

			for _, name := range []string{instructions, directory + "reviewer" + suffix, directory + "a-1" + suffix, directory + strings.Repeat("a", 64) + suffix} {
				if !implementation.AllowsNativePath(name) {
					t.Errorf("rejected native output %q", name)
				}
			}

			for _, name := range []string{
				"", "../" + instructions, "/" + instructions, ".openlune/ownership.json",
				otherInstructions, otherAgent, ".claude/CLAUDE.md",
				directory + suffix, directory + "../reviewer" + suffix,
				directory + "nested/reviewer" + suffix, directory + "Reviewer" + suffix,
				directory + "reviewer" + suffix + "/extra", directory + strings.Repeat("a", 65) + suffix,
			} {
				if implementation.AllowsNativePath(name) {
					t.Errorf("accepted unsafe or unsupported native output %q", name)
				}
			}
		})
	}
}

func TestMappingFailuresAndInheritance(t *testing.T) {
	for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		for _, capabilities := range [][]spec.Capability{nil, {}, {"files.read"}, {"files.find"}, {"files.search"}, {"files.find", "files.search"}, {"shell.execute"}} {
			agent := spec.Agent{
				Name:         "reviewer",
				Description:  "Quotes: \"yes\"\n---\ntools: [execute]",
				Instructions: spec.Source{Content: []byte("body\n")},
				Capabilities: capabilities,
			}
			setup := spec.Setup{Agents: map[string]spec.Agent{"reviewer": agent}}
			compilation, err := implementation.Compile(setup)
			bad := len(capabilities) == 1 && capabilities[0] == "shell.execute"

			if implementation.Definition().Identity.Client == client.ClaudeCode && capabilities != nil && len(capabilities) == 0 {
				bad = true
			}

			if implementation.Definition().Identity.Client == client.CopilotCLI && len(capabilities) == 1 && (capabilities[0] == "files.find" || capabilities[0] == "files.search") {
				bad = true
			}

			if (err != nil) != bad {
				t.Fatalf("%s %v: %v", implementation.Definition().Identity.Client, capabilities, err)
			}

			if err == nil {
				frontmatter, _, found := strings.Cut(strings.TrimPrefix(string(compilation.Files[0].Content), "---\n"), "---\n\n")
				var metadata struct {
					Name        string   `yaml:"name"`
					Description string   `yaml:"description"`
					Tools       []string `yaml:"tools"`
				}
				decoder := yaml.NewDecoder(strings.NewReader(frontmatter))
				decoder.KnownFields(true)

				if !found || decoder.Decode(&metadata) != nil || metadata.Description != agent.Description {
					t.Fatal("manifest strings altered native frontmatter structure")
				}
			}

			if err == nil && capabilities == nil {
				if !compilation.Agents["reviewer"].Capabilities.Inherited || strings.Contains(string(compilation.Files[0].Content), "\ntools:") {
					t.Fatal("omitted capabilities lost inheritance")
				}
			}
		}
	}
}
