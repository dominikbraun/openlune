package antigravity_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/antigravity"
	"github.com/dominikbraun/openlune/internal/spec"

	"go.yaml.in/yaml/v3"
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
			name:         "read",
			capabilities: []spec.Capability{"files.read"},
			tools:        []string{"view_file"},
		},
		{
			name:         "find",
			capabilities: []spec.Capability{"files.find"},
			tools:        []string{"list_dir", "find_by_name"},
		},
		{
			name:         "search",
			capabilities: []spec.Capability{"files.search"},
			tools:        []string{"grep_search"},
		},
		{
			name:         "read find search",
			capabilities: []spec.Capability{"files.read", "files.find", "files.search"},
			tools:        []string{"view_file", "list_dir", "find_by_name", "grep_search"},
		},
		{
			name:         "write",
			capabilities: []spec.Capability{"files.write"},
			tools:        []string{"write_to_file", "replace_file_content", "multi_replace_file_content"},
		},
		{
			name:         "fetch",
			capabilities: []spec.Capability{"web.fetch"},
			tools:        []string{"read_url_content"},
		},
		{
			name:         "web search",
			capabilities: []spec.Capability{"web.search"},
			tools:        []string{"search_web"},
		},
		{
			name:         "shell",
			capabilities: []spec.Capability{"shell.exec"},
			tools:        []string{"run_command"},
		},
		{
			name:         "delegate",
			capabilities: []spec.Capability{"agents.delegate"},
			tools:        []string{"invoke_subagent", "manage_subagents"},
		},
		{
			name:         "web shell delegation",
			capabilities: []spec.Capability{"web.fetch", "web.search", "shell.exec", "agents.delegate"},
			tools:        []string{"read_url_content", "search_web", "run_command", "invoke_subagent", "manage_subagents"},
		},
		{
			name:         "native only",
			capabilities: []spec.Capability{},
			native:       []string{"manage_task", "define_subagent", "schedule"},
			tools:        []string{"manage_task", "define_subagent", "schedule"},
		},
		{
			name:         "new portable and native",
			capabilities: []spec.Capability{"web.fetch", "shell.exec", "agents.delegate"},
			native:       []string{"run_command", "invoke_subagent", "manage_subagents", "custom_native_tool", "custom_native_tool"},
			tools:        []string{"read_url_content", "run_command", "invoke_subagent", "manage_subagents", "custom_native_tool"},
		},
		{
			name:         "portable and native",
			capabilities: []spec.Capability{"files.read", "files.write"},
			native:       []string{"run_command", "view_file", "custom_native_tool"},
			tools:        []string{"view_file", "write_to_file", "replace_file_content", "multi_replace_file_content", "run_command", "custom_native_tool"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := []byte("---\nmodel: do-not-interpret\n---\n\n$HOME {{literal}}\r\n")
			model := " pRo "
			agent := spec.Agent{
				Name:         "review-2",
				Description:  "Review: \"literal\"\n---\n",
				Instructions: spec.Source{Content: body},
				Capabilities: test.capabilities,
				NativeTools:  test.native,
				Model:        &model,
			}
			setup := spec.Setup{Agents: map[string]spec.Agent{"reviewer": agent}}
			compiled, err := (antigravity.Adapter{}).Compile(setup)
			if err != nil {
				t.Fatal(err)
			}

			repeated, err := (antigravity.Adapter{}).Compile(setup)
			if err != nil || !reflect.DeepEqual(compiled, repeated) {
				t.Fatal("compilation changed on repetition", err)
			}

			file := compiled.Files[0]
			frontmatter, prompt, found := strings.Cut(strings.TrimPrefix(string(file.Content), "---\n"), "---\n\n")
			var native struct {
				Name                     string   `yaml:"name"`
				Description              string   `yaml:"description"`
				Subagent                 bool     `yaml:"subagent"`
				ExcludeDefaultComponents *bool    `yaml:"excludeDefaultComponents"`
				InheritMcp               *bool    `yaml:"inheritMcp"`
				Tools                    []string `yaml:"tools"`
				Model                    string   `yaml:"model"`
			}
			decoder := yaml.NewDecoder(strings.NewReader(frontmatter))
			decoder.KnownFields(true)
			if !found || decoder.Decode(&native) != nil || prompt != string(body) || native.Name != agent.Name || native.Description != agent.Description || native.Model != model || !native.Subagent {
				t.Fatalf("native profile changed metadata or body: %q", file.Content)
			}

			if !reflect.DeepEqual(native.Tools, test.tools) || !reflect.DeepEqual(compiled.Agents["reviewer"].Tools, test.tools) || compiled.Agents["reviewer"].Capabilities.Inherited != (test.capabilities == nil) {
				t.Fatalf("tool selection changed: %#v", native.Tools)
			}

			if test.capabilities == nil {
				if native.ExcludeDefaultComponents != nil || native.InheritMcp != nil {
					t.Fatal("omitted tools changed Antigravity defaults")
				}
			} else if native.ExcludeDefaultComponents == nil || !*native.ExcludeDefaultComponents || native.InheritMcp == nil || *native.InheritMcp {
				t.Fatal("explicit tools retained default built-ins or inherited MCP")
			}

			if file.Path != ".agents/agents/reviewer.md" {
				t.Fatal(file.Path)
			}

			body[0] = '!'
			if !strings.HasSuffix(string(file.Content), prompt) {
				t.Fatal("rendered body aliases input")
			}
		})
	}
}

func TestNativeModelRequests(t *testing.T) {
	for _, model := range []string{"", "inherit", "flash_lite", "flash", "pro", " FlAsH_lItE ", "\tPRO\n"} {
		agent := spec.Agent{Name: "reviewer"}
		if model != "" {
			agent.Model = &model
		}

		compiled, err := (antigravity.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"review": agent}})
		if err != nil {
			t.Fatal(err)
		}

		frontmatter, _, _ := strings.Cut(strings.TrimPrefix(string(compiled.Files[0].Content), "---\n"), "---\n\n")
		var native struct{ Model *string }
		if err := yaml.Unmarshal([]byte(frontmatter), &native); err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(native.Model, agent.Model) || compiled.Agents["review"].Model.Inherited != (agent.Model == nil) || compiled.Agents["review"].Model.Value != model {
			t.Fatalf("native model request changed: %#v", compiled.Agents["review"])
		}
	}

	for _, model := range []string{"gateway/custom-model", "gemini-4-pro", "pro[effort=high]", "pro\"\n---\nselector"} {
		_, err := (antigravity.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"review": {
			Name:  "reviewer",
			Model: &model,
		}}})
		if err == nil || !strings.Contains(err.Error(), "antigravity agent \"review\" model: unknown model tier") {
			t.Fatalf("non-tier model request was accepted or lost context: %q %v", model, err)
		}
	}
}

func TestEffortDeviatesToClientDefault(t *testing.T) {
	effort := "high"
	compiled, err := (antigravity.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"reviewer": {
		Name:   "reviewer",
		Effort: &effort,
	}}})
	want := []adapter.Deviation{{
		Resource: spec.Resource{
			Kind: spec.AgentKind,
			ID:   "reviewer",
		},
		Message: "Antigravity custom agents have no effort setting; the declared effort is not applied.",
	}}
	if err != nil || !reflect.DeepEqual(compiled.Deviations, want) || !compiled.Agents["reviewer"].Effort.Inherited || bytes.Contains(compiled.Files[0].Content, []byte("high")) {
		t.Fatalf("unsupported effort was rejected, rendered or left unnamed: %#v %v", compiled.Deviations, err)
	}
}

func TestUnsupportedAgentSemantics(t *testing.T) {
	for _, test := range []struct {
		name  string
		agent spec.Agent
	}{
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
				NativeTools: []string{"run_command"},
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
			compiled, err := (antigravity.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"reviewer": test.agent}})
			if err == nil || !strings.Contains(err.Error(), "antigravity agent \"reviewer\"") || len(compiled.Files) != 0 {
				t.Fatalf("unsupported declaration did not fail atomically with context: %v", err)
			}
		})
	}
}

func TestReadFindSearchCompositionIsDeterministicAndDeduplicated(t *testing.T) {
	want := []string{"view_file", "list_dir", "find_by_name", "grep_search"}
	for _, capabilities := range [][]spec.Capability{
		{"files.read", "files.find", "files.search"},
		{"files.read", "files.search", "files.find"},
		{"files.find", "files.read", "files.search"},
		{"files.find", "files.search", "files.read"},
		{"files.search", "files.read", "files.find"},
		{"files.search", "files.find", "files.read", "files.find"},
	} {
		compiled, err := (antigravity.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"review": {
			Name:         "reviewer",
			Capabilities: capabilities,
			NativeTools:  []string{"grep_search", "list_dir", "view_file", "find_by_name", "grep_search"},
		}}})
		if err != nil {
			t.Fatal(err)
		}

		if !slices.Equal(compiled.Agents["review"].Tools, want) {
			t.Fatalf("capabilities %v produced tools %v; want %v", capabilities, compiled.Agents["review"].Tools, want)
		}
	}
}

func TestMCPTransportsExposureAndLaunchBoundary(t *testing.T) {
	for _, transport := range []string{"stdio", "http"} {
		for _, tools := range [][]string{nil, {"*"}, {"read", "*"}, {"read", "custom.tool(arg)"}} {
			t.Run(transport+"/"+strings.Join(tools, ","), func(t *testing.T) {
				server := spec.MCPServer{
					Name:            "server/name",
					Transport:       transport,
					URL:             "https://example.invalid/${env:HOST}/mcp?literal=$VALUE",
					Command:         "never-render",
					Arguments:       []string{"$HOME", "${literal}"},
					Environment:     map[string]string{"TOKEN": "never-render"},
					EnvironmentFrom: map[string]spec.EnvironmentSources{"TOKEN": {"secret:token", "env:TOKEN"}},
					Tools:           tools,
					Launcher: &spec.MCPLauncher{
						Command:   "/absolute/path with spaces/openlune",
						Arguments: []string{"mcp", "launch", "--binding", "saved-binding"},
					},
				}
				compiled, err := (antigravity.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"server": server}})
				if err != nil {
					t.Fatal(err)
				}

				entry := compiled.Entries[0]
				var native map[string]json.RawMessage
				if err := json.Unmarshal(entry.Content, &native); err != nil {
					t.Fatal(err)
				}

				if entry.Path != ".agents/mcp_config.json" || entry.Object != "mcpServers" || entry.Key != server.Name || bytes.Contains(entry.Content, []byte("never-render")) || bytes.Contains(entry.Content, []byte("TOKEN")) || bytes.Contains(entry.Content, []byte("secret:")) {
					t.Fatalf("wrong native entry or leaked server configuration: %s", entry.Content)
				}

				if transport == "http" {
					if string(native["serverUrl"]) != mustJSON(server.URL) || native["httpUrl"] != nil || native["command"] != nil || native["args"] != nil {
						t.Fatalf("HTTP entry did not preserve URL or inherited launcher: %s", entry.Content)
					}
				} else if string(native["command"]) != mustJSON(server.Launcher.Command) || string(native["args"]) != mustJSON(server.Launcher.Arguments) {
					t.Fatalf("stdio did not use saved launcher: %s", entry.Content)
				}

				if tools == nil || slices.Contains(tools, "*") {
					if native["enabledTools"] != nil {
						t.Fatal("all-tools exposure was narrowed")
					}
				} else if string(native["enabledTools"]) != mustJSON(tools) {
					t.Fatalf("explicit exposure changed: %s", entry.Content)
				}

				if !reflect.DeepEqual(compiled.MCP["server"].Tools, tools) || compiled.MCP["server"].Inherited != (tools == nil) {
					t.Fatal("exposure metadata changed omitted/empty choice")
				}
			})
		}
	}

	server := spec.MCPServer{
		Name:      "server",
		Transport: "unknown",
	}
	if _, err := (antigravity.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"server": server}}); err == nil || !strings.Contains(err.Error(), "antigravity MCP server \"server\"") {
		t.Fatalf("invalid native requirement did not identify server: %v", err)
	}
}

func TestEmptyMCPExposureDeviatesToAllTools(t *testing.T) {
	for _, transport := range []string{"stdio", "http"} {
		t.Run(transport, func(t *testing.T) {
			compiled, err := (antigravity.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"server": {
				Name:      "server",
				Transport: transport,
				URL:       "https://example.invalid/mcp",
				Tools:     []string{},
				Launcher:  &spec.MCPLauncher{Command: "/absolute/openlune"},
			}}})
			if err != nil || len(compiled.Deviations) != 1 || compiled.Deviations[0].Resource.ID != "server" || !strings.Contains(compiled.Deviations[0].Message, "every tool") {
				t.Fatalf("empty exposure was rejected or silently broadened: %#v %v", compiled.Deviations, err)
			}

			if bytes.Contains(compiled.Entries[0].Content, []byte("enabledTools")) || !reflect.DeepEqual(compiled.MCP["server"].Tools, []string{"*"}) {
				t.Fatalf("review or native entry hides the all-tool exposure: %s %#v", compiled.Entries[0].Content, compiled.MCP)
			}
		})
	}
}

func TestSkillsAndInstructionBytes(t *testing.T) {
	instructions := []byte("---\nliteral: true\n---\r\n")
	skillBody := []byte("---\nname: review-code\ndescription: Review\n---\n$HOME\r\n")
	skill := spec.Skill{
		Metadata: spec.SkillMetadata{
			Name:        "review-code",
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
	compiled, err := (antigravity.Adapter{}).Compile(spec.Setup{
		Instructions: map[string]spec.Instructions{"project": {Source: spec.Source{Content: instructions}}},
		Skills:       map[string]spec.Skill{"review": skill},
	})
	if err != nil {
		t.Fatal(err)
	}

	if compiled.Files[0].Path != "AGENTS.md" || !bytes.Equal(compiled.Files[0].Content, instructions) || !bytes.Equal(compiled.Files[1].Content, skillBody) || compiled.Files[2].Executable == nil || !*compiled.Files[2].Executable || compiled.Skills["review"].Directory != ".agents/skills/review" || !slices.Equal(compiled.Skills["review"].InvocationNames, []string{"review-code"}) {
		t.Fatal("instructions, literal skills, executable intent or native invocation changed")
	}
}

func TestOwnershipPaths(t *testing.T) {
	a := antigravity.Adapter{}
	for _, path := range []string{"AGENTS.md", ".agents/agents/review.md", ".agents/skills/review/SKILL.md", ".agents/skills/review/scripts/check"} {
		if !a.AllowsNativePath(path) {
			t.Fatal("rejected managed path", path)
		}
	}

	for _, path := range []string{"GEMINI.md", ".agents/mcp_config.json", ".agents/agents/../review.md", ".agents/agents/review/extra.md", ".agents/skills/review/../outside"} {
		if a.AllowsNativePath(path) {
			t.Fatal("accepted unmanaged path", path)
		}
	}

	if !a.AllowsJSONEntry(".agents/mcp_config.json", "mcpServers", "server") || a.AllowsJSONEntry(".agents/mcp_config.json", "other", "server") || !a.AllowsSkillFile(".agents/skills/review/SKILL.md", "review") || a.AllowsSkillFile(".agents/skills/review/SKILL.md", "other") {
		t.Fatal("ownership permission escaped its native resource")
	}
}

func TestJSONCSupportIsScopedToMCPPath(t *testing.T) {
	a := antigravity.Adapter{}
	if !a.AllowsJSONC(".agents/mcp_config.json") || a.AllowsJSONC(".agents/mcp_config.json.backup") || a.AllowsJSONC(".cursor/mcp.json") || a.AllowsJSONC(".mcp.json") {
		t.Fatal("JSONC syntax support escaped the native MCP settings path")
	}
}

func mustJSON(value any) string {
	content, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}

	return string(content)
}

func TestScopedInstructionsBecomeGlobRules(t *testing.T) {
	compiled, err := (antigravity.Adapter{}).Compile(spec.Setup{Instructions: map[string]spec.Instructions{
		"frontend": {
			Source: spec.Source{Content: []byte("Frontend\n")},
			Paths:  []string{"*.tsx", "web/**"},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}

	want := "---\ntrigger: glob\nglobs: \"*.tsx,web/**\"\n---\n\nFrontend\n"
	if len(compiled.Files) != 1 || compiled.Files[0].Path != ".agents/rules/frontend.md" || string(compiled.Files[0].Content) != want || len(compiled.Deviations) != 0 {
		t.Fatalf("files = %+v, deviations = %+v; want one quoted glob rule and no deviation", compiled.Files, compiled.Deviations)
	}

	if !(antigravity.Adapter{}).AllowsNativePath(".agents/rules/frontend.md") || (antigravity.Adapter{}).AllowsNativePath(".agents/rules/frontend/extra.md") {
		t.Fatal("rule ownership does not match the rendered path")
	}
}

func TestInexpressibleScopedInstructionsDeviate(t *testing.T) {
	for name, instructions := range map[string]spec.Instructions{
		"comma": {
			Source: spec.Source{Content: []byte("Frontend\n")},
			Paths:  []string{"web/**/*.{ts,tsx}"},
		},
		"size": {
			Source: spec.Source{Content: bytes.Repeat([]byte("x"), 24000)},
			Paths:  []string{"web/**"},
		},
	} {
		compiled, err := (antigravity.Adapter{}).Compile(spec.Setup{Instructions: map[string]spec.Instructions{"frontend": instructions}})
		if err != nil {
			t.Fatal(name, err)
		}

		if len(compiled.Files) != 0 || len(compiled.Deviations) != 1 {
			t.Fatalf("%s: files = %+v, deviations = %+v; want no file and one deviation", name, compiled.Files, compiled.Deviations)
		}
	}
}
