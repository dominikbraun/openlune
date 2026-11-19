package adapter_test

import (
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestNativeToolComposition(t *testing.T) {
	for _, implementation := range []adapter.Adapter{copilot.Adapter{}, claudecode.Adapter{}} {
		id := implementation.Definition().Client
		t.Run(string(id), func(t *testing.T) {
			read := "read"
			native := "web"
			qualified := "server/tool"
			duplicateRead := read

			if id == client.ClaudeCode {
				read = "Read"
				native = "Agent(worker, researcher)"
				qualified = "mcp__server__tool"
				duplicateRead = read
			}

			for _, test := range []struct {
				name         string
				capabilities []spec.Capability
				native       []string
				want         []string
				wantError    string
			}{
				{
					name: "inherited",
				},
				{
					name:   "empty additions preserve inheritance",
					native: []string{},
				},
				{
					name:         "native only",
					capabilities: []spec.Capability{},
					native:       []string{native},
					want:         []string{native},
				},
				{
					name:         "union deduplicates and preserves order",
					capabilities: []spec.Capability{"files.read"},
					native:       []string{native, duplicateRead, native, "FutureTool-v2"},
					want:         []string{read, native, "FutureTool-v2"},
				},
				{
					name:         "distinct spelling stays client owned",
					capabilities: []spec.Capability{},
					native:       []string{"FutureTool", "futuretool"},
					want:         []string{"FutureTool", "futuretool"},
				},
				{
					name:         "empty additions preserve portable tools",
					capabilities: []spec.Capability{"files.read"},
					native:       []string{},
					want:         []string{read},
				},
				{
					name:      "cannot extend inherited tools",
					native:    []string{native},
					wantError: "requires explicit capabilities",
				},
				{
					name:         "wildcard",
					capabilities: []spec.Capability{},
					native:       []string{"*"},
					wantError:    "wildcard",
				},
				{
					name:         "padded wildcard",
					capabilities: []spec.Capability{},
					native:       []string{" * "},
					wantError:    "wildcard",
				},
				{
					name:         "MCP namespace is deferred",
					capabilities: []spec.Capability{},
					native:       []string{qualified},
					wantError:    "namespace-qualified",
				},
				{
					name:         "blank",
					capabilities: []spec.Capability{},
					native:       []string{" "},
					wantError:    "nonblank",
				},
				{
					name:         "NUL",
					capabilities: []spec.Capability{},
					native:       []string{"Bad\x00Tool"},
					wantError:    "NUL",
				},
			} {
				t.Run(test.name, func(t *testing.T) {
					setup := spec.Setup{Agents: map[string]spec.Agent{
						"worker": {
							Name:         "worker",
							Description:  "Do the requested work.",
							Instructions: spec.Source{Content: []byte("Work carefully.\n")},
							Capabilities: test.capabilities,
							NativeTools:  test.native,
						},
					}}
					result, err := implementation.Compile(setup)
					if test.wantError != "" {
						if err == nil || !strings.Contains(err.Error(), test.wantError) || len(result.Files) != 0 {
							t.Fatalf("expected %q without artifacts, got %v", test.wantError, err)
						}

						return
					}
					if err != nil {
						t.Fatal(err)
					}

					agent := result.Agents["worker"]
					if !reflect.DeepEqual(agent.Tools, test.want) || !reflect.DeepEqual(agent.NativeTools, test.native) {
						t.Fatalf("lost composition or provenance: %#v", agent)
					}

					var metadata struct {
						Tools []string
					}
					frontmatter := strings.SplitN(string(result.Files[0].Content), "---", 3)[1]
					if err := yaml.Unmarshal([]byte(frontmatter), &metadata); err != nil {
						t.Fatal(err)
					}

					if !reflect.DeepEqual(metadata.Tools, test.want) {
						t.Fatalf("rendered tools = %#v, want %#v", metadata.Tools, test.want)
					}

					if len(test.native) > 0 && !strings.Contains(strings.Join(agent.Capabilities.Disclosures, " "), "Explicit native tool requests") {
						t.Fatal("missing native access disclosure")
					}

					repeated, err := implementation.Compile(setup)
					if err != nil || !reflect.DeepEqual(result, repeated) {
						t.Fatal("nondeterministic compilation", err)
					}

					if len(agent.Tools) > 0 {
						agent.Tools[0] = "changed"
					}
					if len(agent.NativeTools) > 0 {
						agent.NativeTools[0] = "changed"
					}

					fresh, err := implementation.Compile(setup)
					if err != nil || !reflect.DeepEqual(fresh, repeated) {
						t.Fatal("returned slices alias inputs or each other", err)
					}
				})
			}
		})
	}
}

func TestNativeAdditionsDoNotHidePortableDeviations(t *testing.T) {
	compiled, err := (copilot.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{
		"worker": {
			Name:         "worker",
			Description:  "Find files.",
			Capabilities: []spec.Capability{"files.find"},
			NativeTools:  []string{"search"},
		},
	}})
	if err != nil || len(compiled.Deviations) != 1 || !reflect.DeepEqual(compiled.Agents["worker"].Tools, []string{"search"}) {
		t.Fatalf("native addition hid the broader portable grant: %#v %v", compiled.Deviations, err)
	}
}

func TestComposeToolsDeduplicatesSeparateCapabilityGrants(t *testing.T) {
	mapping := adapter.CapabilityMapping{Granted: []adapter.Tool{
		{
			Name:         "Read",
			Capabilities: []spec.Capability{"files.read"},
		},
		{
			Name:         "Bash",
			Capabilities: []spec.Capability{"shell.exec"},
		},
		{
			Name:         "Read",
			Capabilities: []spec.Capability{"shell.exec"},
		},
	}}
	got, err := adapter.ComposeTools(mapping, []string{"Read", "Bash(npm *)", "Bash(npm *)", "read"})
	want := []string{"Read", "Bash", "Bash(npm *)", "read"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("composition = %#v, %v; want %#v", got, err, want)
	}
}
