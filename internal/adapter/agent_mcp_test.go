package adapter_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/antigravity"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/codex"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/adapter/cursor"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestAgentMCPAccess(t *testing.T) {
	for _, test := range []struct {
		name         string
		adapter      adapter.Adapter
		capabilities []spec.Capability
		skills       []string
		mcp          []string
		wantTools    []string
		wantProfile  string
		wantNot      string
		wantDeviates string
		wantError    string
	}{
		{
			name:         "claude explicit tools gain the server by native name",
			adapter:      claudecode.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			mcp:          []string{"probe"},
			wantTools:    []string{"Read", "mcp__runtime-probe__*"},
			wantProfile:  `tools: ["Read","mcp__runtime-probe__*"]`,
		},
		{
			name:         "claude omitted MCP keeps the explicit list",
			adapter:      claudecode.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			wantTools:    []string{"Read"},
			wantNot:      "mcp__",
		},
		{
			name:         "claude empty MCP keeps the explicit list",
			adapter:      claudecode.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			mcp:          []string{},
			wantTools:    []string{"Read"},
			wantNot:      "mcp__",
		},
		{
			name:    "claude inherited tools already include the server",
			adapter: claudecode.Adapter{},
			mcp:     []string{"probe"},
			wantNot: "ools:",
		},
		{
			name:        "claude inherited tools drop every server",
			adapter:     claudecode.Adapter{},
			mcp:         []string{},
			wantProfile: `disallowedTools: ["mcp__*"]`,
			wantNot:     "\ntools:",
		},
		{
			name:        "claude inherited tools drop skills and servers",
			adapter:     claudecode.Adapter{},
			skills:      []string{},
			mcp:         []string{},
			wantProfile: `disallowedTools: ["Skill","mcp__*"]`,
		},
		{
			name:         "claude undeclared server",
			adapter:      claudecode.Adapter{},
			capabilities: []spec.Capability{},
			mcp:          []string{"search"},
			wantError:    `unknown MCP server "search"`,
		},
		{
			name:         "copilot explicit tools gain the server",
			adapter:      copilot.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			mcp:          []string{"probe"},
			wantTools:    []string{"read", "runtime-probe/*"},
			wantProfile:  `tools: ["read","runtime-probe/*"]`,
		},
		{
			name:         "copilot empty MCP keeps the explicit list",
			adapter:      copilot.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			mcp:          []string{},
			wantTools:    []string{"read"},
		},
		{
			name:    "copilot inherited tools already include the server",
			adapter: copilot.Adapter{},
			mcp:     []string{"probe"},
			wantNot: "tools:",
		},
		{
			name:         "copilot cannot withhold servers from inherited tools",
			adapter:      copilot.Adapter{},
			mcp:          []string{},
			wantNot:      "tools:",
			wantDeviates: "can use every MCP server",
		},
		{
			name:         "antigravity explicit tools inherit every server",
			adapter:      antigravity.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			mcp:          []string{"probe"},
			wantTools:    []string{"view_file"},
			wantProfile:  "excludeDefaultComponents: true\ninheritMcp: true\n",
			wantDeviates: "inherits every MCP server",
		},
		{
			name:         "antigravity explicit tools exclude servers",
			adapter:      antigravity.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			mcp:          []string{},
			wantTools:    []string{"view_file"},
			wantProfile:  "inheritMcp: false\n",
		},
		{
			name:    "antigravity inherited tools keep servers",
			adapter: antigravity.Adapter{},
			mcp:     []string{"probe"},
			wantNot: "inheritMcp",
		},
		{
			name:        "antigravity inherited tools drop servers",
			adapter:     antigravity.Adapter{},
			mcp:         []string{},
			wantProfile: "subagent: true\ninheritMcp: false\n",
			wantNot:     "tools:",
		},
		{
			name:    "codex inherits listed servers",
			adapter: codex.Adapter{},
			mcp:     []string{"probe"},
		},
		{
			name:         "codex cannot withhold servers",
			adapter:      codex.Adapter{},
			mcp:          []string{},
			wantDeviates: "inherits the MCP servers of the parent session",
		},
		{
			name:    "cursor inherits listed servers",
			adapter: cursor.Adapter{},
			mcp:     []string{"probe"},
		},
		{
			name:         "cursor cannot withhold servers",
			adapter:      cursor.Adapter{},
			mcp:          []string{},
			wantDeviates: "inherits the MCP servers of the parent session",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			compiled, err := test.adapter.Compile(spec.Setup{
				Agents: map[string]spec.Agent{
					"worker": {
						Name:         "worker",
						Description:  "Do the work.",
						Capabilities: test.capabilities,
						Skills:       test.skills,
						MCP:          test.mcp,
					},
				},
				MCP: map[string]spec.MCPServer{
					"probe": {
						Name:      "runtime-probe",
						Transport: "stdio",
						Command:   "python3",
						Launcher:  spec.MCPLauncher{Command: "/bin/openlune"},
					},
				},
			})
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("error = %v, want %q", err, test.wantError)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			agent := compiled.Agents["worker"]
			if !reflect.DeepEqual(agent.Tools, test.wantTools) || !reflect.DeepEqual(agent.MCP, test.mcp) {
				t.Fatalf("tools %#v, mcp %#v; want %#v, %#v", agent.Tools, agent.MCP, test.wantTools, test.mcp)
			}

			var profile string

			for _, file := range compiled.Files {
				if file.Resource.Kind == spec.AgentKind {
					profile = string(file.Content)
				}
			}

			if !strings.Contains(profile, test.wantProfile) || test.wantNot != "" && strings.Contains(profile, test.wantNot) {
				t.Fatalf("unexpected profile:\n%s", profile)
			}

			var deviations []adapter.Deviation

			for _, deviation := range compiled.Deviations {
				if deviation.Resource.Kind == spec.AgentKind {
					deviations = append(deviations, deviation)
				}
			}

			if test.wantDeviates == "" {
				if len(deviations) != 0 {
					t.Fatalf("unexpected deviations: %#v", deviations)
				}

				return
			}

			if len(deviations) != 1 || !strings.Contains(deviations[0].Message, test.wantDeviates) {
				t.Fatalf("deviations = %#v, want %q", deviations, test.wantDeviates)
			}
		})
	}
}
