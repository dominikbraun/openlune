package adapter_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilotcli"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestSkillsFailUntilNativeRenderingIsImplemented(t *testing.T) {
	for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		setup := spec.Setup{
			Instructions: &spec.Instructions{Source: spec.Source{Content: []byte("Existing instructions.\n")}},
			Skills: map[string]spec.Skill{
				"review": {Metadata: spec.SkillMetadata{Name: "native-review"}},
			},
		}

		compilation, err := implementation.Compile(setup)
		if err == nil || !strings.Contains(err.Error(), "skill rendering is not implemented") {
			t.Fatalf("adapter %s silently omitted skills: %v", implementation.Definition().Identity.Client, err)
		}

		if !reflect.DeepEqual(compilation, adapter.Compilation{}) {
			t.Fatal("failed skill compilation returned partial configuration")
		}
	}
}
