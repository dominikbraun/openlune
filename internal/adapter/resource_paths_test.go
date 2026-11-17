package adapter_test

import (
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/antigravity"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/codex"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/adapter/cursor"
)

func TestRecordedPathsRequirePortableResourceIDs(t *testing.T) {
	for _, test := range []struct {
		implementation adapter.Adapter
		agentDirectory string
		agentSuffix    string
		skillDirectory string
	}{
		{
			implementation: copilot.Adapter{},
			agentDirectory: ".github/agents/",
			agentSuffix:    ".agent.md",
			skillDirectory: ".github/skills/",
		},
		{
			implementation: claudecode.Adapter{},
			agentDirectory: ".claude/agents/",
			agentSuffix:    ".md",
			skillDirectory: ".claude/skills/",
		},
		{
			implementation: codex.Adapter{},
			agentDirectory: ".codex/agents/",
			agentSuffix:    ".toml",
			skillDirectory: ".agents/skills/",
		},
		{
			implementation: cursor.Adapter{},
			agentDirectory: ".cursor/agents/",
			agentSuffix:    ".md",
			skillDirectory: ".cursor/skills/",
		},
		{
			implementation: antigravity.Adapter{},
			agentDirectory: ".agents/agents/",
			agentSuffix:    ".md",
			skillDirectory: ".agents/skills/",
		},
	} {
		t.Run(string(test.implementation.Definition().Client), func(t *testing.T) {
			for _, id := range []string{"my_server", "2fa-helper", "release.v2", "Upper", "nul.txt", "trailing.", "trailing ", "../escape", "a\x01b"} {
				valid := id == "my_server" || id == "2fa-helper" || id == "release.v2"

				for _, name := range []string{test.agentDirectory + id + test.agentSuffix, test.skillDirectory + id + "/SKILL.md"} {
					if test.implementation.AllowsNativePath(name) != valid {
						t.Errorf("recorded path %q: want allowed=%v", name, valid)
					}
				}
			}
		})
	}
}
