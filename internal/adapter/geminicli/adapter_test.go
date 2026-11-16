package geminicli_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/dominikbraun/openlune/internal/adapter/geminicli"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestAgentToolsAndLiteralContent(t *testing.T) {
	for _, test := range []struct {
		name         string
		capabilities []spec.Capability
		native       []string
		tools        []string
	}{
		{name: "inherited"},
		{
			name:         "empty",
			capabilities: []spec.Capability{},
			tools:        []string{},
		},
		{
			name:         "portable and native",
			capabilities: []spec.Capability{"files.read", "files.find", "files.search", "files.write"},
			native:       []string{"run_shell_command", "read_file", "discovered_tool_custom"},
			tools:        []string{"read_file", "list_directory", "glob", "grep_search", "write_file", "replace", "run_shell_command", "discovered_tool_custom"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := []byte("---\nmodel: do-not-interpret\n---\n\n$HOME {{literal}}\r\n")
			model := "custom/deployment[blue]"
			agent := spec.Agent{
				Name:         "review_2",
				Description:  "Review: \"literal\"\n---\n",
				Instructions: spec.Source{Content: body},
				Capabilities: test.capabilities,
				NativeTools:  test.native,
				Model:        &model,
			}
			setup := spec.Setup{Agents: map[string]spec.Agent{"reviewer": agent}}
			compiled, err := (geminicli.Adapter{}).Compile(setup)
			if err != nil {
				t.Fatal(err)
			}

			repeated, err := (geminicli.Adapter{}).Compile(setup)
			if err != nil || !reflect.DeepEqual(compiled, repeated) {
				t.Fatal("compilation changed on repetition", err)
			}

			file := compiled.Files[0]
			frontmatter, prompt, found := strings.Cut(strings.TrimPrefix(string(file.Content), "---\n"), "---\n\n")
			var native struct {
				Name        string   `yaml:"name"`
				Description string   `yaml:"description"`
				Kind        string   `yaml:"kind"`
				Tools       []string `yaml:"tools"`
				Model       string   `yaml:"model"`
			}
			decoder := yaml.NewDecoder(strings.NewReader(frontmatter))
			decoder.KnownFields(true)
			if !found || decoder.Decode(&native) != nil || prompt != string(body) || native.Name != agent.Name || native.Description != agent.Description || native.Model != model || native.Kind != "local" {
				t.Fatalf("native profile changed metadata or body: %q", file.Content)
			}

			if !reflect.DeepEqual(native.Tools, test.tools) || !reflect.DeepEqual(compiled.Agents["reviewer"].Tools, test.tools) || compiled.Agents["reviewer"].Capabilities.Inherited != (test.capabilities == nil) {
				t.Fatalf("tool selection changed: %#v", native.Tools)
			}

			if file.Path != ".gemini/agents/reviewer.md" {
				t.Fatal(file.Path)
			}

			body[0] = '!'
			if !strings.HasSuffix(string(file.Content), prompt) {
				t.Fatal("rendered body aliases input")
			}
		})
	}
}

func TestUnsupportedAgentSemantics(t *testing.T) {
	effort := "high"
	for _, test := range []struct {
		name  string
		agent spec.Agent
	}{
		{
			name: "effort",
			agent: spec.Agent{
				Name:   "reviewer",
				Effort: &effort,
			},
		},
		{
			name:  "invalid name",
			agent: spec.Agent{Name: "Reviewer Name"},
		},
		{
			name: "unsupported capability",
			agent: spec.Agent{
				Name:         "reviewer",
				Capabilities: []spec.Capability{"shell"},
			},
		},
		{
			name: "inherited plus native",
			agent: spec.Agent{
				Name:        "reviewer",
				NativeTools: []string{"run_shell_command"},
			},
		},
		{
			name: "MCP native grant",
			agent: spec.Agent{
				Name:         "reviewer",
				Capabilities: []spec.Capability{},
				NativeTools:  []string{"mcp_server_tool"},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			compiled, err := (geminicli.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"reviewer": test.agent}})
			if err == nil || !strings.Contains(err.Error(), "gemini-cli agent \"reviewer\"") || len(compiled.Files) != 0 {
				t.Fatalf("unsupported declaration did not fail atomically with context: %v", err)
			}
		})
	}
}

func TestMCPTransportsExposureAndLaunchBoundary(t *testing.T) {
	for _, transport := range []string{"stdio", "http"} {
		for _, tools := range [][]string{nil, {}, {"*"}, {"read", "*"}, {"read", "custom.tool(arg)"}} {
			t.Run(transport+"/"+strings.Join(tools, ","), func(t *testing.T) {
				server := spec.MCPServer{
					Name:        "server/name",
					Transport:   transport,
					URL:         "https://example.invalid/${env:HOST}/mcp?literal=$VALUE",
					Command:     "never-render",
					Arguments:   []string{"$HOME", "${literal}"},
					Environment: map[string]string{"TOKEN": "never-render"},
					Tools:       tools,
					Launcher: spec.MCPLauncher{
						Command:   "/absolute/path with spaces/openlune",
						Arguments: []string{"mcp", "launch", "--binding", "saved-binding"},
					},
				}
				compiled, err := (geminicli.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"server": server}})
				if err != nil {
					t.Fatal(err)
				}

				entry := compiled.Entries[0]
				var native map[string]json.RawMessage
				if err := json.Unmarshal(entry.Content, &native); err != nil {
					t.Fatal(err)
				}

				if entry.Path != ".gemini/settings.json" || entry.Object != "mcpServers" || entry.Key != server.Name || bytes.Contains(entry.Content, []byte("never-render")) || bytes.Contains(entry.Content, []byte("TOKEN")) {
					t.Fatalf("wrong native entry or leaked server configuration: %s", entry.Content)
				}

				if transport == "http" {
					if string(native["httpUrl"]) != mustJSON(server.URL) || native["command"] != nil || native["args"] != nil {
						t.Fatalf("HTTP entry did not preserve URL or inherited launcher: %s", entry.Content)
					}
				} else if string(native["command"]) != mustJSON(server.Launcher.Command) || string(native["args"]) != mustJSON(server.Launcher.Arguments) {
					t.Fatalf("stdio did not use saved launcher: %s", entry.Content)
				}

				if tools == nil || slices.Contains(tools, "*") {
					if native["includeTools"] != nil {
						t.Fatal("all-tools exposure was narrowed")
					}
				} else if string(native["includeTools"]) != mustJSON(tools) {
					t.Fatalf("explicit exposure changed: %s", entry.Content)
				}

				if !reflect.DeepEqual(compiled.MCP["server"].Tools, tools) || compiled.MCP["server"].Inherited != (tools == nil) {
					t.Fatal("exposure metadata changed omitted/empty choice")
				}
			})
		}
	}

	for _, server := range []spec.MCPServer{
		{
			Name:      "server",
			Transport: "stdio",
		},
		{
			Name:      "server",
			Transport: "http",
		},
	} {
		if _, err := (geminicli.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"server": server}}); err == nil || !strings.Contains(err.Error(), "gemini-cli MCP server \"server\"") {
			t.Fatalf("invalid native requirement did not identify server: %v", err)
		}
	}
}

func TestSkillsAndInstructionBytes(t *testing.T) {
	instructions := []byte("---\nliteral: true\n---\r\n")
	skillBody := []byte("---\nname: 'review:code'\ndescription: Review\n---\n$HOME\r\n")
	skill := spec.Skill{
		Metadata: spec.SkillMetadata{
			Name:        "review:code",
			Description: "Review",
		},
		Source: spec.SkillSource{
			Path: "skills/original",
			Files: []spec.SkillFile{
				{
					Path:    "SKILL.md",
					Content: skillBody,
				},
				{
					Path:       "scripts/check",
					Content:    []byte{0, 1, 2},
					Executable: true,
				},
			},
		},
	}
	compiled, err := (geminicli.Adapter{}).Compile(spec.Setup{
		Instructions: &spec.Instructions{Source: spec.Source{Content: instructions}},
		Skills:       map[string]spec.Skill{"review": skill},
	})
	if err != nil {
		t.Fatal(err)
	}

	if compiled.Files[0].Path != "GEMINI.md" || !bytes.Equal(compiled.Files[0].Content, instructions) || !bytes.Equal(compiled.Files[1].Content, skillBody) || compiled.Files[2].Executable == nil || !*compiled.Files[2].Executable || compiled.Skills["review"].Directory != ".gemini/skills/review" || !slices.Equal(compiled.Skills["review"].InvocationNames, []string{"review-code"}) {
		t.Fatal("instructions, literal skills, executable intent or native invocation changed")
	}

	other := skill
	other.Metadata.Name = "Review-code"
	if _, err := (geminicli.Adapter{}).Compile(spec.Setup{Skills: map[string]spec.Skill{"review": skill, "other": other}}); err == nil || !strings.Contains(err.Error(), "conflicts with skill") {
		t.Fatalf("native skill invocation collision went unnoticed: %v", err)
	}
}

func TestOwnershipPaths(t *testing.T) {
	a := geminicli.Adapter{}
	for _, path := range []string{"GEMINI.md", ".gemini/agents/review.md", ".gemini/skills/review/SKILL.md", ".gemini/skills/review/scripts/check"} {
		if !a.AllowsNativePath(path) {
			t.Fatal("rejected managed path", path)
		}
	}

	for _, path := range []string{"AGENTS.md", ".gemini/settings.json", ".gemini/agents/../review.md", ".gemini/agents/review/extra.md", ".gemini/skills/review/../outside"} {
		if a.AllowsNativePath(path) {
			t.Fatal("accepted unmanaged path", path)
		}
	}

	if !a.AllowsJSONEntry(".gemini/settings.json", "mcpServers", "server") || a.AllowsJSONEntry(".gemini/settings.json", "other", "server") || !a.AllowsSkillFile(".gemini/skills/review/SKILL.md", "review") || a.AllowsSkillFile(".gemini/skills/review/SKILL.md", "other") {
		t.Fatal("ownership permission escaped its native resource")
	}
}

func mustJSON(value any) string {
	content, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}

	return string(content)
}
