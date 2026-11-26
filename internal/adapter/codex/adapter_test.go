package codex_test

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/codex"
	"github.com/dominikbraun/openlune/internal/spec"

	"github.com/pelletier/go-toml/v2"
)

func TestInstructionsAgentsAndSkillsPreserveLiteralContent(t *testing.T) {
	instructions := []byte("---\r\nnot: metadata\r\n---\r\n$(keep) {{literal}}\r\n")
	model := "custom/model-name"
	effort := "ultra"
	setup := spec.Setup{
		Instructions: map[string]spec.Instructions{"project": {Source: spec.Source{Content: instructions}}},
		Agents: map[string]spec.Agent{
			"reviewer": {
				Name:         "Custom reviewer",
				Description:  "Review \"quoted\" changes",
				Instructions: spec.Source{Content: instructions},
				Model:        &model,
				Effort:       &effort,
			},
		},
		Skills: map[string]spec.Skill{
			"review": {
				Metadata: spec.SkillMetadata{
					Name:        "review-code",
					Description: "Review code",
				},
				Source: spec.SkillSource{
					Path: "skills/review",
					Files: []spec.SkillFile{
						{
							Path:    "SKILL.md",
							Content: instructions,
						},
						{
							Path:       "run.sh",
							Content:    []byte("#!/bin/sh\nexit 1\n"),
							Executable: true,
						},
					},
				},
			},
		},
	}
	compiled, err := (codex.Adapter{}).Compile(setup)
	if err != nil {
		t.Fatal(err)
	}

	if len(compiled.Files) != 4 || !bytes.Equal(compiled.Files[0].Content, instructions) || compiled.Files[0].Path != "AGENTS.md" {
		t.Fatalf("instruction output: %#v", compiled.Files)
	}

	var native map[string]any
	if err := toml.Unmarshal(compiled.Files[1].Content, &native); err != nil {
		t.Fatal(err)
	}

	if native["developer_instructions"] != string(instructions) || native["model"] != model || native["model_reasoning_effort"] != effort || native["name"] != "Custom reviewer" {
		t.Fatalf("agent lost native values or instruction bytes: %#v", native)
	}

	if compiled.Files[1].Path != ".codex/agents/reviewer.toml" || !compiled.Agents["reviewer"].Capabilities.Inherited || compiled.Agents["reviewer"].Tools != nil {
		t.Fatalf("agent discovery/settings: %#v", compiled.Agents)
	}

	if compiled.Skills["review"].Directory != ".agents/skills/review" || !bytes.Equal(compiled.Files[2].Content, instructions) || !*compiled.Files[3].Executable {
		t.Fatalf("skill bytes, directory or execute intent changed: %#v", compiled.Skills)
	}

	compiled.Files[0].Content[0] = '!'
	if instructions[0] != '-' {
		t.Fatal("compile aliased source bytes")
	}
}

func TestAgentToolChoicesDeviateToInheritance(t *testing.T) {
	for _, agent := range []spec.Agent{
		{Capabilities: []spec.Capability{}},
		{Capabilities: []spec.Capability{"files.read"}},
		{NativeTools: []string{"shell"}},
	} {
		agent.Name = "reviewer"
		compiled, err := (codex.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"reviewer": agent}})
		want := []adapter.Deviation{{
			Resource: spec.Resource{
				Kind: spec.AgentKind,
				ID:   "reviewer",
			},
			Message: "Codex cannot restrict this agent's tools; the agent inherits every tool of the parent session.",
		}}
		if err != nil || !reflect.DeepEqual(compiled.Deviations, want) || !compiled.Agents["reviewer"].Capabilities.Inherited {
			t.Fatalf("tool choice %#v was rejected or inherited without a named deviation: %#v %v", agent, compiled.Deviations, err)
		}
	}

	compiled, err := (codex.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"inherited": {Name: "inherited"}}})
	if err != nil || compiled.Deviations != nil {
		t.Fatal(compiled.Deviations, err)
	}

	var native map[string]any
	if err := toml.Unmarshal(compiled.Files[0].Content, &native); err != nil {
		t.Fatal(err)
	}

	for _, key := range []string{"model", "model_reasoning_effort", "tools"} {
		if _, found := native[key]; found {
			t.Fatalf("inherited setting %s became explicit", key)
		}
	}
}

func TestMCPTransportsExposureAndSavedLaunch(t *testing.T) {
	for _, transport := range []string{"stdio", "http"} {
		for _, tools := range [][]string{nil, {}, {"lookup"}, {"*"}, {"*", "lookup"}} {
			server := spec.MCPServer{
				Name:            "native.with/@punctuation:2",
				Transport:       transport,
				URL:             "https://example.invalid/mcp?literal=${TOKEN}&q={{keep}}",
				Command:         "do-not-export",
				Arguments:       []string{"$(literal)"},
				Environment:     map[string]string{"TOKEN": "do-not-export"},
				EnvironmentFrom: map[string]spec.EnvironmentSources{"TOKEN": {"secret:key", "env:TOKEN"}},
				Tools:           tools,
				Launcher: spec.MCPLauncher{
					Command:   "/stable path/openlune",
					Arguments: []string{"mcp", "run", "--root", "/project path", "--server", "probe"},
				},
			}
			compiled, err := (codex.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"probe": server}})
			if err != nil {
				t.Fatal(err)
			}

			entry := compiled.Entries[0]
			var native map[string]json.RawMessage
			if err := json.Unmarshal(entry.Content, &native); err != nil {
				t.Fatal(err)
			}

			if entry.Path != ".codex/config.toml" || entry.Format != "toml" || entry.Object != "mcp_servers" || entry.Key != server.Name || bytes.Contains(entry.Content, []byte("do-not-export")) || bytes.Contains(entry.Content, []byte("secret:")) {
				t.Fatalf("MCP native destination or secret boundary: %#v", entry)
			}

			if transport == "stdio" {
				var command string
				var args []string
				if err := json.Unmarshal(native["command"], &command); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(native["args"], &args); err != nil {
					t.Fatal(err)
				}
				if command != server.Launcher.Command || !reflect.DeepEqual(args, server.Launcher.Arguments) || native["url"] != nil {
					t.Fatalf("stdio launcher changed: %s", entry.Content)
				}
			} else {
				var url string
				if err := json.Unmarshal(native["url"], &url); err != nil {
					t.Fatal(err)
				}
				if url != server.URL || native["command"] != nil || native["args"] != nil {
					t.Fatalf("HTTP URL changed or local launcher emitted: %s", entry.Content)
				}
			}

			all := tools == nil || len(tools) != 0 && tools[0] == "*"
			if all != (native["enabled_tools"] == nil) {
				t.Fatalf("exposure omitted/empty/wildcard intent changed: tools=%#v native=%s", tools, entry.Content)
			}

			if !all {
				var enabled []string
				if err := json.Unmarshal(native["enabled_tools"], &enabled); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(enabled, tools) {
					t.Fatalf("explicit exposure changed: %#v != %#v", enabled, tools)
				}
			}
		}
	}
}

func TestMCPNamesFollowCodexCharacterSet(t *testing.T) {
	for _, transport := range []string{"stdio", "http"} {
		for _, name := range []string{"Team_Search9:@/.-", "_", ":", "@", "/", ".", "-", "9", strings.Repeat("Server_", 30)} {
			t.Run(transport+"/"+name, func(t *testing.T) {
				compiled, err := (codex.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{
					"stable-id": {
						Name:      name,
						Transport: transport,
						URL:       "https://example.invalid/mcp",
						Launcher:  spec.MCPLauncher{Command: "/openlune"},
					},
				}})
				if err != nil || compiled.Entries[0].Key != name {
					t.Fatalf("supported native name was rejected or rewritten: %q: %v", name, err)
				}
			})
		}

		for _, name := range []string{"Team search", " leading", "trailing ", "bad\tname", "bad\nname", "name\n", "bad\rname", "工具", "", "x+y", "x\\y", "x#y", "x*y", "x\"y", "bad\x00name", "\xff"} {
			t.Run(transport+"/invalid/"+strconv.Quote(name), func(t *testing.T) {
				_, err := (codex.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{
					"stable-id": {
						Name:      name,
						Transport: transport,
						URL:       "https://example.invalid/mcp",
						Launcher:  spec.MCPLauncher{Command: "/openlune"},
					},
				}})
				if err == nil || !strings.Contains(err.Error(), "Codex MCP server \"stable-id\"") || !strings.Contains(err.Error(), strconv.Quote(name)) || !strings.Contains(err.Error(), `^[a-zA-Z0-9_:@/.-]+$`) {
					t.Fatalf("invalid native name lacked its client, resource, authored name or constraint: %q: %v", name, err)
				}
			})
		}
	}
}

func TestNativeOutputBoundaries(t *testing.T) {
	implementation := codex.Adapter{}
	for _, path := range []string{"AGENTS.md", ".codex/agents/review.toml", ".agents/skills/review/SKILL.md"} {
		if !implementation.AllowsNativePath(path) {
			t.Fatalf("valid output rejected: %s", path)
		}
	}

	for _, path := range []string{"AGENTS.override.md", ".codex/config.toml", ".codex/agents/../escape.toml", ".agents/skills/review/../escape"} {
		if implementation.AllowsNativePath(path) {
			t.Fatalf("unsupported whole-file output accepted: %s", path)
		}
	}

	// Ownership authorization retains older keys independently of runtime names.
	if !implementation.AllowsTOMLEntry(".codex/config.toml", "mcp_servers", "server name") || implementation.AllowsTOMLEntry(".codex/config.toml", "agents", "server") {
		t.Fatal("TOML entry authorization changed")
	}
}

func TestMCPForwardsAllEnvironmentSourceNamesOnlyForStdio(t *testing.T) {
	const syntheticValue = "synthetic-inherited-value-${literal}"
	t.Setenv("Z_SOURCE", syntheticValue)
	t.Setenv("A_SOURCE", "")
	orderedSources := map[string]spec.EnvironmentSources{
		"TOKEN": {"secret:credential", "env:Z_SOURCE", "env:A_SOURCE", "env:Z_SOURCE"},
		"OTHER": {"env:M_SOURCE", "secret:other-credential", "env:A_SOURCE"},
	}

	for _, test := range []struct {
		name      string
		transport string
		sources   map[string]spec.EnvironmentSources
		want      []string
	}{
		{
			name:      "all ordered alternatives across destinations",
			transport: "stdio",
			sources:   orderedSources,
			want:      []string{"A_SOURCE", "M_SOURCE", "Z_SOURCE"},
		},
		{
			name:      "credential only",
			transport: "stdio",
			sources:   map[string]spec.EnvironmentSources{"TOKEN": {"secret:credential"}},
		},
		{
			name:      "no references",
			transport: "stdio",
		},
		{
			name:      "HTTP does not forward launcher environment",
			transport: "http",
			sources:   orderedSources,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := spec.CloneEnvironmentFrom(test.sources)
			compiled, err := (codex.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{
				"probe": {
					Name:            "probe",
					Transport:       test.transport,
					URL:             "https://example.invalid/mcp",
					EnvironmentFrom: test.sources,
					Launcher:        spec.MCPLauncher{Command: "/stable/openlune"},
				},
			}})
			if err != nil {
				t.Fatal(err)
			}

			entry := compiled.Entries[0]
			var native map[string]json.RawMessage
			if err := json.Unmarshal(entry.Content, &native); err != nil {
				t.Fatal(err)
			}

			var forwarded []string
			if raw, present := native["env_vars"]; present {
				if err := json.Unmarshal(raw, &forwarded); err != nil {
					t.Fatal(err)
				}
				if test.want == nil {
					t.Fatalf("unexpected env_vars: %s", raw)
				}
			}

			if !reflect.DeepEqual(forwarded, test.want) || !reflect.DeepEqual(test.sources, before) {
				t.Fatalf("forwarded source names or fallback order changed: env_vars=%v sources=%v", forwarded, test.sources)
			}

			if bytes.Contains(entry.Content, []byte(syntheticValue)) || bytes.Contains(entry.Content, []byte("credential")) || bytes.Contains(entry.Content, []byte("TOKEN")) || bytes.Contains(entry.Content, []byte("OTHER")) {
				t.Fatalf("native entry contains a value, credential or destination instead of source names: %s", entry.Content)
			}
		})
	}
}

func TestMCPRequiresPreparedLauncherOrHTTPURL(t *testing.T) {
	for _, server := range []spec.MCPServer{
		{
			Name:      "probe",
			Transport: "stdio",
			Command:   "unprepared-command",
		},
		{
			Name:      "probe",
			Transport: "http",
		},
		{
			Name:      "probe",
			Transport: "unsupported",
		},
	} {
		_, err := (codex.Adapter{}).Compile(spec.Setup{MCP: map[string]spec.MCPServer{"probe": server}})
		if err == nil || !strings.Contains(err.Error(), "Codex MCP server \"probe\"") {
			t.Fatalf("invalid launch boundary lacked resource context: %v", err)
		}
	}
}
