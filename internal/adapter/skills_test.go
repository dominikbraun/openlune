package adapter_test

import (
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilotcli"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestSkillRenderingFailsUntilImplemented(t *testing.T) {
	for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		t.Run(string(implementation.Definition().Identity.Client), func(t *testing.T) {
			result, err := implementation.Compile(spec.Setup{
				Instructions: &spec.Instructions{Source: spec.Source{Content: []byte("Guidance.\n")}},
				Skills: map[string]spec.Skill{
					"review": {
						Metadata: spec.SkillMetadata{
							Name:        "review-changes",
							Description: "Review changes.",
						},
						Source: spec.SkillSource{Path: "skills/review"},
					},
				},
			})

			if err == nil || !strings.Contains(err.Error(), "skill rendering is not implemented") || len(result.Files) != 0 || len(result.Entries) != 0 {
				t.Fatalf("skills were silently dropped or partially rendered: %#v, %v", result, err)
			}
		})
	}
}
