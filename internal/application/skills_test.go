package application_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/planning"
)

func TestSkillApplyStopsBeforeConfirmationAndMCPPreparation(t *testing.T) {
	for _, clientID := range []client.ID{client.CopilotCLI, client.ClaudeCode} {
		t.Run(string(clientID), func(t *testing.T) {
			root, planner := mcpFixture(t, managedManifest+"skills:\n  review: {source: skills/review}\n")
			write(t, root, "openlune/skills/review/SKILL.md", []byte("---\nname: review\ndescription: Review changes.\n---\n"))
			service := application.Service{Planner: planner}
			before := plan(t, planner, root, clientID)
			confirmations := 0
			result, err := service.Apply(ctx, application.Request{
				RepositoryRoot: root,
				Client:         clientID,
				Confirm: func(context.Context, planning.Result) (bool, error) {
					confirmations++
					return true, nil
				},
			})

			if err == nil || !strings.Contains(err.Error(), "skill publication is not implemented") || confirmations != 0 || result.Changed != 0 || result.Resolved != 0 || result.Installed != 0 {
				t.Fatalf("apply performed work before rejecting unpublished skills: %#v, %v, confirmations = %d", result, err, confirmations)
			}

			after := plan(t, planner, root, clientID)
			if !reflect.DeepEqual(before, after) {
				t.Fatal("blocked apply changed configuration or dependency inputs")
			}
		})
	}
}
