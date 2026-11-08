package adapter_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilotcli"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestRegistryRequiresExplicitUniqueIdentity(t *testing.T) {
	copilot, claude := copilotcli.Adapter{}, claudecode.Adapter{}
	registry, err := adapter.NewRegistry(copilot, claude)

	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []client.ID{client.CopilotCLI, client.ClaudeCode} {
		p, err := registry.Lookup(id)

		if err != nil || p.Definition().Identity.Client != id {
			t.Fatalf("lookup %q: adapter=%v error=%v", id, p, err)
		}
	}

	for _, id := range []client.ID{"", "vendor-with-no-integration"} {
		if _, err := registry.Lookup(id); err == nil {
			t.Fatalf("lookup %q silently selected a client", id)
		}
	}

	for _, implementations := range [][]adapter.Adapter{
		{nil}, {copilot, copilot}, {invalidAdapter{}},
	} {
		if _, err := adapter.NewRegistry(implementations...); err == nil {
			t.Fatalf("accepted invalid registry: %v", implementations)
		}
	}
}

// Reserved integration names must not imply native-format or tool support.
func TestUnqualifiedCompilersRejectRatherThanSilentlyDropSpecs(t *testing.T) {
	for _, p := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		t.Run(string(p.Definition().Identity.Client), func(t *testing.T) {
			definition := p.Definition()

			if len(definition.SupportedResources) != 0 || len(definition.Compatibility) != 0 {
				t.Fatal("placeholder adapter advertises qualified support")
			}

			for _, setup := range []spec.Setup{
				{},
				{Instructions: &spec.Instructions{Source: spec.Source{Content: []byte("project guidance")}}},
				{Agents: map[string]spec.Agent{
					"reviewer": {
						Name:         "reviewer",
						Capabilities: []spec.Capability{"files.read"},
					},
				}},
			} {
				compilation, err := p.Compile(setup)

				if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(compilation, adapter.Compilation{}) {
					t.Fatalf("unqualified compile returned artifacts or success: %#v, %v", compilation, err)
				}
			}
		})
	}
}

type invalidAdapter struct{}

func (invalidAdapter) Definition() adapter.Definition { return adapter.Definition{} }
func (invalidAdapter) Compile(spec.Setup) (adapter.Compilation, error) {
	panic("registry validation must not compile specs")
}
