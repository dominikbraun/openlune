package adapter_test

import (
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

func TestRegistryDefinitionsAreDeterministicAndIndependent(t *testing.T) {
	first, err := adapter.NewRegistry(copilotcli.Adapter{}, claudecode.Adapter{})
	if err != nil {
		t.Fatal(err)
	}

	second, err := adapter.NewRegistry(claudecode.Adapter{}, copilotcli.Adapter{})
	if err != nil {
		t.Fatal(err)
	}

	definitions := first.Definitions()

	if !reflect.DeepEqual(definitions, second.Definitions()) {
		t.Fatal("registration order changed adapter definitions")
	}

	definitions[0].InstructionPaths[0] = "changed"

	if !reflect.DeepEqual(first.Definitions(), second.Definitions()) {
		t.Fatal("definition slices alias adapter state")
	}
}

type invalidAdapter struct{}

func (invalidAdapter) Definition() adapter.Definition { return adapter.Definition{} }
func (invalidAdapter) Compile(spec.Setup) (adapter.Compilation, error) {
	panic("registry validation must not compile specs")
}

func (invalidAdapter) AllowsNativePath(string) bool { return false }
