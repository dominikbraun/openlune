package grokbuild_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/grokbuild"
	"github.com/dominikbraun/openlune/internal/spec"

	"go.yaml.in/yaml/v3"
)

func TestNativeAgentModelsEffortAndPrompt(t *testing.T) {
	for _, test := range []struct {
		name   string
		model  *string
		effort *string
		want   *string
	}{
		{name: "inherit"},
		{
			name:  "explicit inheritance",
			model: setting("inherit"),
			want:  setting("inherit"),
		},
		{
			name:  "native selector with effort",
			model: setting("claude-opus-5[effort=high,context=300k]"),
			want:  setting("claude-opus-5[effort=high,context=300k]"),
		},
		{
			name:   "effort composition",
			model:  setting("future-model"),
			effort: setting("future-value"),
			want:   setting("future-model[effort=future-value]"),
		},
		{
			name:   "preserve native parameters",
			model:  setting("claude-opus-5[context=300k,fast=false]"),
			effort: setting("high"),
			want:   setting("claude-opus-5[context=300k,fast=false,effort=high]"),
		},
		{
			name:   "empty native parameters",
			model:  setting("composer-2.5[]"),
			effort: setting("high"),
			want:   setting("composer-2.5[effort=high]"),
		},
		{
			name:   "already matching effort",
			model:  setting("model[effort=high,context=300k]"),
			effort: setting("high"),
			want:   setting("model[effort=high,context=300k]"),
		},
		{
			name:  "opaque native model",
			model: setting("gateway/deployment?literal=${MODEL}\n---\n"),
			want:  setting("gateway/deployment?literal=${MODEL}\n---\n"),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := []byte("---\nmodel: authored-frontmatter\n---\r\n\n{{literal}} $HOME")
			agent := spec.Agent{
				Name:         "reviewer",
				Description:  "Review: \"literal\"\n---\n",
				Instructions: spec.Source{Content: body},
				Model:        test.model,
				Effort:       test.effort,
			}
			setup := spec.Setup{Agents: map[string]spec.Agent{"review": agent}}
			compiled, err := (grokbuild.Adapter{}).Compile(setup)
			if err != nil {
				t.Fatal(err)
			}

			repeated, err := (grokbuild.Adapter{}).Compile(setup)
			if err != nil || !reflect.DeepEqual(compiled, repeated) {
				t.Fatal("compilation changed on repetition", err)
			}

			file := compiled.Files[0]
			frontmatter, prompt, found := strings.Cut(strings.TrimPrefix(string(file.Content), "---\n"), "---\n\n")
			var native struct {
				Name        string  `yaml:"name"`
				Description string  `yaml:"description"`
				Model       *string `yaml:"model"`
			}
			decoder := yaml.NewDecoder(strings.NewReader(frontmatter))
			decoder.KnownFields(true)
			if !found || decoder.Decode(&native) != nil || !reflect.DeepEqual(native.Model, test.want) || native.Name != agent.Name || native.Description != agent.Description || prompt != string(body) || file.Path != ".cursor/agents/review.md" {
				t.Fatalf("invalid profile or changed prompt: %q", file.Content)
			}

			metadata := compiled.Agents["review"]
			if metadata.Model.Inherited != (test.model == nil) || metadata.Effort.Inherited != (test.effort == nil) || !metadata.Capabilities.Inherited || metadata.Tools != nil {
				t.Fatalf("changed declared settings or inherited tools: %#v", metadata)
			}

			if test.model != nil && metadata.Model.Value != *test.model || test.effort != nil && metadata.Effort.Value != *test.effort {
				t.Fatal("review metadata lost authored model or effort")
			}
		})
	}
}

func TestPortableEffort(t *testing.T) {
	for _, tc := range []struct {
		name                string
		model, wantModel    *string
		inherited, deviates bool
	}{
		{"omitted model", nil, nil, true, true},
		{"inherit model", setting("inherit"), setting("inherit"), true, true},
		{"concrete model", setting("future-model"), setting("future-model[effort=high]"), false, false},
		{"inline effort wins", setting("future-model[effort=low]"), setting("future-model[effort=low]"), true, false},
		{"inline matching effort wins", setting("future-model[context=300k,effort=high]"), setting("future-model[context=300k,effort=high]"), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := (grokbuild.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{
				"review": {Name: "reviewer", Description: "Review changes.", Model: tc.model, Effort: setting("high"), EffortIsDefault: true},
			}})
			if err != nil {
				t.Fatal(err)
			}
			metadata := result.Agents["review"].Effort
			if metadata.Inherited != tc.inherited || !tc.inherited && metadata.Value != "high" || (len(result.Deviations) > 0) != tc.deviates {
				t.Fatalf("effort=%#v, deviations=%#v", metadata, result.Deviations)
			}
			native, _, _ := strings.Cut(strings.TrimPrefix(string(result.Files[0].Content), "---\n"), "---\n\n")
			var profile struct {
				Model *string `yaml:"model"`
			}
			if err := yaml.Unmarshal([]byte(native), &profile); err != nil || !reflect.DeepEqual(profile.Model, tc.wantModel) {
				t.Fatalf("native profile = %q (%v), want model %v", native, err, tc.wantModel)
			}
		})
	}
}

func TestAgentToolChoicesDeviateToInheritance(t *testing.T) {
	for _, agent := range []spec.Agent{
		{Capabilities: []spec.Capability{}},
		{Capabilities: []spec.Capability{"files.read", "files.find", "files.search"}},
		{NativeTools: []string{"read"}},
	} {
		agent.Name = "reviewer"
		compiled, err := (grokbuild.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"review": agent}})
		want := []adapter.Deviation{{
			Resource: spec.Resource{
				Kind: spec.AgentKind,
				ID:   "review",
			},
			Message: "Grok Build cannot restrict this agent's tools; the agent inherits every tool of the parent session.",
		}}
		metadata := compiled.Agents["review"]
		if err != nil || !reflect.DeepEqual(compiled.Deviations, want) || !metadata.Capabilities.Inherited || metadata.NativeTools != nil || strings.Contains(string(compiled.Files[0].Content), "tools") {
			t.Fatalf("tool choice %#v was rejected or inherited without a named deviation: %#v %v", agent, compiled.Deviations, err)
		}
	}
}

func TestUnsupportedAgentSettings(t *testing.T) {
	for _, test := range []struct {
		name  string
		agent spec.Agent
	}{
		{
			name:  "effort with inherited model",
			agent: spec.Agent{Effort: setting("high")},
		},
		{
			name: "effort with explicit inherit",
			agent: spec.Agent{
				Model:  setting("inherit"),
				Effort: setting("high"),
			},
		},
		{
			name: "conflicting effort",
			agent: spec.Agent{
				Model:  setting("model[effort=low]"),
				Effort: setting("high"),
			},
		},
		{
			name: "parameter injection",
			agent: spec.Agent{
				Model:  setting("model"),
				Effort: setting("high,context=300k"),
			},
		},
		{
			name: "conflicting duplicate effort",
			agent: spec.Agent{
				Model:  setting("model[effort=high,effort=low]"),
				Effort: setting("high"),
			},
		},
		{
			name: "malformed parameters during composition",
			agent: spec.Agent{
				Model:  setting("model[unclosed"),
				Effort: setting("high"),
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.agent.Name = "reviewer"
			compiled, err := (grokbuild.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"review": test.agent}})
			if err == nil || !strings.Contains(err.Error(), "grok-build agent \"review\"") || len(compiled.Files) != 0 {
				t.Fatalf("unsupported declaration did not fail with context: %v", err)
			}
		})
	}
}

func TestMCPTransportsAndSavedLaunch(t *testing.T) {
	for _, transport := range []string{"stdio", "http"} {
		for _, tools := range [][]string{nil, {"*"}, {"read", "*"}} {
			t.Run(transport+"/"+strings.Join(tools, ","), func(t *testing.T) {
				server := spec.MCPServer{
					Name:        "Server/name",
					Transport:   transport,
					URL:         "https://example.invalid/${env:HOST}/mcp?literal=$VALUE",
					Command:     "never-render",
					Arguments:   []string{"$HOME", "${literal}"},
					Environment: map[string]string{"TOKEN": "never-render"},
					Tools:       tools,
					Launcher: &spec.MCPLauncher{
						Command:   "/absolute/path with spaces/openlune",
						Arguments: []string{"mcp", "launch", "--binding", "saved-binding"},
					},
				}
				compiled, err := (grokbuild.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"server": server}})
				if err != nil {
					t.Fatal(err)
				}

				entry := compiled.Entries[0]
				var native map[string]json.RawMessage
				if err := json.Unmarshal(entry.Content, &native); err != nil {
					t.Fatal(err)
				}

				if entry.Path != ".cursor/mcp.json" || entry.Object != "mcpServers" || entry.Key != server.Name || bytes.Contains(entry.Content, []byte("never-render")) || bytes.Contains(entry.Content, []byte("TOKEN")) || native["tools"] != nil {
					t.Fatalf("wrong entry or leaked settings: %s", entry.Content)
				}

				if transport == "http" {
					if string(native["url"]) != mustJSON(server.URL) || native["command"] != nil || native["args"] != nil {
						t.Fatalf("HTTP did not preserve URL or emitted launcher: %s", entry.Content)
					}
				} else if string(native["command"]) != mustJSON(server.Launcher.Command) || string(native["args"]) != mustJSON(server.Launcher.Arguments) || string(native["type"]) != `"stdio"` {
					t.Fatalf("stdio did not use saved launcher: %s", entry.Content)
				}

				if !reflect.DeepEqual(compiled.MCP["server"].Tools, tools) || compiled.MCP["server"].Inherited != (tools == nil) {
					t.Fatal("review metadata changed explicit exposure")
				}
			})
		}
	}
}

func TestMCPExposureDeviationsAndFailures(t *testing.T) {
	for _, transport := range []string{"stdio", "http"} {
		for _, tools := range [][]string{{}, {"read"}} {
			server := spec.MCPServer{
				Name:      "server",
				Transport: transport,
				URL:       "https://example.invalid/mcp",
				Tools:     tools,
				Launcher:  &spec.MCPLauncher{Command: "/absolute/openlune"},
			}
			compiled, err := (grokbuild.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"server": server}})
			want := []adapter.Deviation{{
				Resource: spec.Resource{
					Kind: spec.MCPKind,
					ID:   "server",
				},
				Message: "Grok Build cannot limit this server's tools; every tool the server advertises is exposed.",
			}}
			if err != nil || !reflect.DeepEqual(compiled.Deviations, want) || !reflect.DeepEqual(compiled.MCP["server"].Tools, []string{"*"}) {
				t.Fatalf("restricted exposure %v was rejected or broadened without a named deviation: %#v %v", tools, compiled.Deviations, err)
			}
		}
	}

	server := spec.MCPServer{
		Name:      "server",
		Transport: "unknown",
	}
	if _, err := (grokbuild.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"server": server}}); err == nil || !strings.Contains(err.Error(), "grok-build MCP server \"server\"") {
		t.Fatalf("missing transport prerequisite was accepted: %v", err)
	}
}

func TestSkillsInstructionsAndOwnership(t *testing.T) {
	a := grokbuild.Adapter{}
	instructions := []byte("---\nliteral: true\n---\r\n")
	skillBody := []byte("---\nname: review\ndescription: Review\n---\n{{literal}} $HOME\r\n")
	skill := spec.Skill{
		Metadata: spec.SkillMetadata{
			Name:        "review",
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
	compiled, err := a.Compile(spec.Setup{
		Instructions: map[string]spec.Instructions{"project": {Source: spec.Source{Content: instructions}}},
		Skills:       map[string]spec.Skill{"review": skill},
	})
	if err != nil {
		t.Fatal(err)
	}

	if compiled.Files[0].Path != "AGENTS.md" || !bytes.Equal(compiled.Files[0].Content, instructions) || !bytes.Equal(compiled.Files[1].Content, skillBody) || compiled.Files[2].Executable == nil || !*compiled.Files[2].Executable || !slices.Equal(compiled.Skills["review"].InvocationNames, []string{"review"}) || compiled.Skills["review"].Directory != ".cursor/skills/review" {
		t.Fatal("instructions, literal skills or executable intent changed")
	}

	skill.Metadata.Name = "native-other"
	if _, err := a.Compile(spec.Setup{Skills: map[string]spec.Skill{"review": skill}}); err == nil || !strings.Contains(err.Error(), "grok-build skill \"review\" name") {
		t.Fatalf("directory/native name mismatch was accepted: %v", err)
	}

	for _, path := range []string{"AGENTS.md", ".cursor/agents/review.md", ".cursor/skills/review/SKILL.md", ".cursor/skills/review/scripts/check"} {
		if !a.AllowsNativePath(path) {
			t.Fatal("rejected managed path", path)
		}
	}

	for _, path := range []string{"GEMINI.md", ".cursor/mcp.json", ".cursor/agents/../review.md", ".cursor/agents/review/extra.md", ".cursor/skills/review/../outside"} {
		if a.AllowsNativePath(path) {
			t.Fatal("accepted unmanaged path", path)
		}
	}

	if !a.AllowsJSONEntry(".cursor/mcp.json", "mcpServers", "server") || a.AllowsJSONEntry(".cursor/mcp.json", "other", "server") || !a.AllowsSkillFile(".cursor/skills/review/SKILL.md", "review") || a.AllowsSkillFile(".cursor/skills/review/SKILL.md", "other") {
		t.Fatal("ownership permission escaped native resource")
	}
}

func TestJSONCSupportIsScopedToMCPPath(t *testing.T) {
	a := grokbuild.Adapter{}
	if !a.AllowsJSONC(".cursor/mcp.json") || a.AllowsJSONC(".cursor/mcp.json.backup") || a.AllowsJSONC(".agents/mcp_config.json") || a.AllowsJSONC(".mcp.json") {
		t.Fatal("JSONC syntax support escaped the native MCP settings path")
	}
}

func setting(value string) *string {
	return &value
}

func mustJSON(value any) string {
	content, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}

	return string(content)
}

func TestScopedInstructionsWithLineBreakAreNotRendered(t *testing.T) {
	compilation, err := (grokbuild.Adapter{}).Compile(spec.Setup{Instructions: map[string]spec.Instructions{
		"frontend": {
			Source: spec.Source{Content: []byte("Frontend\n")},
			Paths:  []string{"web/**\nalwaysApply: true"},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}

	if len(compilation.Files) != 0 || len(compilation.Deviations) != 1 {
		t.Fatalf("files = %+v, deviations = %+v; want no file and one deviation", compilation.Files, compilation.Deviations)
	}
}
