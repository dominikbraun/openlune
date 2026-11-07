package provider_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/dominikbraun/openlune/internal/provider"
	"github.com/dominikbraun/openlune/internal/provider/claudecode"
	"github.com/dominikbraun/openlune/internal/provider/copilotcli"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestRegistryRequiresExplicitUniqueIdentity(t *testing.T) {
	copilot, claude := copilotcli.Provider{}, claudecode.Provider{}
	registry, err := provider.NewRegistry(copilot, claude)

	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []provider.ID{provider.CopilotCLI, provider.ClaudeCode} {
		p, err := registry.Lookup(id)

		if err != nil || p.Definition().Identity.Provider != id {
			t.Fatalf("lookup %q: provider=%v error=%v", id, p, err)
		}
	}

	for _, id := range []provider.ID{"", "vendor-with-no-integration"} {
		if _, err := registry.Lookup(id); err == nil {
			t.Fatalf("lookup %q silently selected a provider", id)
		}
	}

	for _, implementations := range [][]provider.Provider{
		{nil}, {copilot, copilot}, {invalidProvider{}},
	} {
		if _, err := provider.NewRegistry(implementations...); err == nil {
			t.Fatalf("accepted invalid registry: %v", implementations)
		}
	}
}

// Reserved integration names must not imply native-format or tool support.
func TestUnqualifiedCompilersRejectRatherThanSilentlyDropSpecs(t *testing.T) {
	for _, p := range []provider.Provider{copilotcli.Provider{}, claudecode.Provider{}} {
		t.Run(string(p.Definition().Identity.Provider), func(t *testing.T) {
			definition := p.Definition()

			if len(definition.SupportedResources) != 0 || len(definition.Compatibility) != 0 {
				t.Fatal("placeholder provider advertises qualified support")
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

				if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(compilation, provider.Compilation{}) {
					t.Fatalf("unqualified compile returned artifacts or success: %#v, %v", compilation, err)
				}
			}
		})
	}
}

type invalidProvider struct{}

func (invalidProvider) Definition() provider.Definition { return provider.Definition{} }
func (invalidProvider) Compile(spec.Setup) (provider.Compilation, error) {
	panic("registry validation must not compile specs")
}
