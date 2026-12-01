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
	"github.com/dominikbraun/openlune/internal/adapter/grokbuild"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestAgentSkillAccess(t *testing.T) {
	const denied = `disallowedTools: ["Skill"]`

	for _, test := range []struct {
		name         string
		adapter      adapter.Adapter
		capabilities []spec.Capability
		native       []string
		skills       []string
		wantTools    []string
		wantProfile  string
		wantNot      string
		wantDeviates string
		wantError    string
	}{
		{
			name:         "claude explicit tools gain Skill",
			adapter:      claudecode.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			skills:       []string{"notes"},
			wantTools:    []string{"Read", "Skill"},
			wantProfile:  `tools: ["Read","Skill"]`,
		},
		{
			name:         "claude omitted skills keep the explicit list",
			adapter:      claudecode.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			wantTools:    []string{"Read"},
			wantNot:      "Skill",
		},
		{
			name:         "claude empty skills keep the explicit list",
			adapter:      claudecode.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			skills:       []string{},
			wantTools:    []string{"Read"},
			wantNot:      "Skill",
		},
		{
			name:    "claude inherited tools already include Skill",
			adapter: claudecode.Adapter{},
			skills:  []string{"notes"},
			wantNot: "ools:",
		},
		{
			name:        "claude inherited tools drop Skill",
			adapter:     claudecode.Adapter{},
			skills:      []string{},
			wantProfile: denied,
			wantNot:     "\ntools:",
		},
		{
			name:         "claude native Skill is not repeated",
			adapter:      claudecode.Adapter{},
			capabilities: []spec.Capability{},
			native:       []string{"Skill"},
			skills:       []string{"notes"},
			wantTools:    []string{"Skill"},
		},
		{
			name:         "claude native Skill selector is not overridden",
			adapter:      claudecode.Adapter{},
			capabilities: []spec.Capability{},
			native:       []string{"Skill(notes)"},
			skills:       []string{"notes"},
			wantTools:    []string{"Skill(notes)"},
		},
		{
			name:         "claude empty skills contradict native Skill",
			adapter:      claudecode.Adapter{},
			capabilities: []spec.Capability{},
			native:       []string{"Skill"},
			skills:       []string{},
			wantError:    "skills: [] requests no skills but nativeTools grants Skill",
		},
		{
			name:         "copilot emits nothing for listed skills",
			adapter:      copilot.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			skills:       []string{"notes"},
			wantTools:    []string{"read"},
		},
		{
			name:         "copilot cannot withhold skills",
			adapter:      copilot.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			skills:       []string{},
			wantTools:    []string{"read"},
			wantDeviates: "can still invoke skills",
		},
		{
			name:         "antigravity reads skills with files.read",
			adapter:      antigravity.Adapter{},
			capabilities: []spec.Capability{"files.read"},
			skills:       []string{"notes"},
			wantTools:    []string{"view_file"},
		},
		{
			name:         "antigravity adds view_file",
			adapter:      antigravity.Adapter{},
			capabilities: []spec.Capability{"files.search"},
			skills:       []string{"notes"},
			wantTools:    []string{"grep_search", "view_file"},
			wantProfile:  `tools: ["grep_search","view_file"]`,
			wantDeviates: "also grants files.read",
		},
		{
			name:         "antigravity native view_file needs no deviation",
			adapter:      antigravity.Adapter{},
			capabilities: []spec.Capability{},
			native:       []string{"view_file"},
			skills:       []string{"notes"},
			wantTools:    []string{"view_file"},
		},
		{
			name:    "antigravity inherited tools stay inherited",
			adapter: antigravity.Adapter{},
			skills:  []string{"notes"},
			wantNot: "tools:",
		},
		{
			name:         "antigravity empty skills add nothing",
			adapter:      antigravity.Adapter{},
			capabilities: []spec.Capability{"files.search"},
			skills:       []string{},
			wantTools:    []string{"grep_search"},
		},
		{
			name:    "codex inherits listed skills",
			adapter: codex.Adapter{},
			skills:  []string{"notes"},
		},
		{
			name:         "codex cannot withhold skills",
			adapter:      codex.Adapter{},
			skills:       []string{},
			wantDeviates: "inherits the skills of the parent session",
		},
		{
			name:    "grok-build inherits listed skills",
			adapter: grokbuild.Adapter{},
			skills:  []string{"notes"},
		},
		{
			name:         "grok-build cannot withhold skills",
			adapter:      grokbuild.Adapter{},
			skills:       []string{},
			wantDeviates: "inherits the skills of the parent session",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			compiled, err := test.adapter.Compile(spec.Setup{Agents: map[string]spec.Agent{
				"worker": {
					Name:         "worker",
					Description:  "Do the work.",
					Capabilities: test.capabilities,
					NativeTools:  test.native,
					Skills:       test.skills,
				},
			}})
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
			if !reflect.DeepEqual(agent.Tools, test.wantTools) || !reflect.DeepEqual(agent.Skills, test.skills) {
				t.Fatalf("tools %#v, skills %#v; want %#v, %#v", agent.Tools, agent.Skills, test.wantTools, test.skills)
			}

			profile := string(compiled.Files[0].Content)
			if !strings.Contains(profile, test.wantProfile) || test.wantNot != "" && strings.Contains(profile, test.wantNot) {
				t.Fatalf("unexpected profile:\n%s", profile)
			}

			if test.wantDeviates == "" {
				if len(compiled.Deviations) != 0 {
					t.Fatalf("unexpected deviations: %#v", compiled.Deviations)
				}

				return
			}

			if len(compiled.Deviations) != 1 || !strings.Contains(compiled.Deviations[0].Message, test.wantDeviates) {
				t.Fatalf("deviations = %#v, want %q", compiled.Deviations, test.wantDeviates)
			}
		})
	}
}
