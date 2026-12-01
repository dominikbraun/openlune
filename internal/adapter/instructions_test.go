package adapter_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/antigravity"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/codex"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/adapter/grokbuild"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestScopedInstructionsRenderAsSeparateNativeResources(t *testing.T) {
	project := []byte("---\nnot: metadata\n---\nWhole repository.\n")
	frontend := []byte("---\npaths: [\"literal\"]\n---\nFrontend $(keep) {{literal}}\n")
	setup := spec.Setup{Instructions: map[string]spec.Instructions{
		"project": {Source: spec.Source{Content: project}},
		"frontend": {
			Source: spec.Source{Content: frontend},
			Paths:  []string{"web/**", "docs/*.md"},
		},
		"braces": {
			Source: spec.Source{Content: frontend},
			Paths:  []string{"src/**/*.{ts,tsx}"},
		},
	}}

	for _, test := range []struct {
		implementation adapter.Adapter
		projectPath    string
		// files maps each scoped entry the client expresses to its native
		// file; the others deviate.
		files map[string]artifact.File
	}{
		{
			implementation: claudecode.Adapter{},
			projectPath:    "CLAUDE.md",
			files: map[string]artifact.File{
				"braces": {
					Path:    ".claude/rules/braces.md",
					Content: append([]byte("---\npaths: [\"src/**/*.{ts,tsx}\"]\n---\n\n"), frontend...),
				},
				"frontend": {
					Path:    ".claude/rules/frontend.md",
					Content: append([]byte("---\npaths: [\"web/**\",\"docs/*.md\"]\n---\n\n"), frontend...),
				},
			},
		},
		{
			implementation: copilot.Adapter{},
			projectPath:    ".github/copilot-instructions.md",
			files: map[string]artifact.File{
				"frontend": {
					Path:    ".github/instructions/frontend.instructions.md",
					Content: append([]byte("---\napplyTo: \"web/**,docs/*.md\"\n---\n\n"), frontend...),
				},
			},
		},
		{
			implementation: grokbuild.Adapter{},
			projectPath:    "AGENTS.md",
			files: map[string]artifact.File{
				"frontend": {
					Path:    ".cursor/rules/frontend.mdc",
					Content: append([]byte("---\nglobs: web/**,docs/*.md\nalwaysApply: false\n---\n\n"), frontend...),
				},
			},
		},
		{
			implementation: codex.Adapter{},
			projectPath:    "AGENTS.md",
		},
		{
			implementation: antigravity.Adapter{},
			projectPath:    "AGENTS.md",
			files: map[string]artifact.File{
				"frontend": {
					Path:    ".agents/rules/frontend.md",
					Content: append([]byte("---\ntrigger: glob\nglobs: \"web/**,docs/*.md\"\n---\n\n"), frontend...),
				},
			},
		},
	} {
		t.Run(string(test.implementation.Client()), func(t *testing.T) {
			compilation, err := test.implementation.Compile(setup)
			if err != nil {
				t.Fatal(err)
			}

			want := []artifact.File{}

			for _, id := range []string{"braces", "frontend", "project"} {
				file, expressed := test.files[id]
				if id == "project" {
					file, expressed = artifact.File{
						Path:    test.projectPath,
						Content: project,
					}, true
				}

				deviates := slices.ContainsFunc(compilation.Deviations, func(deviation adapter.Deviation) bool {
					return deviation.Resource == spec.Resource{
						Kind: spec.InstructionsKind,
						ID:   id,
					}
				})

				if deviates == expressed {
					t.Errorf("instructions %s: deviation=%v, want expressed=%v", id, deviates, expressed)
				}

				if expressed {
					file.Resource = spec.Resource{
						Kind: spec.InstructionsKind,
						ID:   id,
					}
					want = append(want, file)
				}
			}

			if !reflect.DeepEqual(compilation.Files, want) {
				t.Fatalf("files = %+v\nwant %+v", compilation.Files, want)
			}

			if compilation.Instructions["project"].Paths != nil || !slices.Equal(compilation.Instructions["frontend"].Paths, []string{"web/**", "docs/*.md"}) || len(compilation.Instructions) != 3 {
				t.Fatalf("review lost declared scope: %#v", compilation.Instructions)
			}

			for _, file := range compilation.Files {
				if !test.implementation.AllowsNativePath(file.Path) {
					t.Errorf("rendered path %s is not an allowed native path", file.Path)
				}
			}
		})
	}
}
