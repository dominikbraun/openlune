package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"

	"github.com/charmbracelet/x/ansi"
)

func TestSkillReviewMetadataMappingsAndBinaryFiles(t *testing.T) {
	license, compatibility, allowedTools := "MIT", "Git required.", "Read Grep"
	data := []byte{'\x00', '\xff', 'a'}

	for _, implementation := range []adapter.Adapter{copilot.Adapter{}, claudecode.Adapter{}} {
		compilation, err := implementation.Compile(spec.Setup{Skills: map[string]spec.Skill{
			"review-id": {
				Metadata: spec.SkillMetadata{
					Name:          "Review Changes",
					Description:   "Review 日本語 changes.\x1b[2J",
					License:       &license,
					Compatibility: &compatibility,
					AllowedTools:  &allowedTools,
					Metadata:      map[string]string{"author": "Team\u202e"},
				},
				Source: spec.SkillSource{
					Path: "skills/source",
					Files: []spec.SkillFile{
						{
							Path:    "SKILL.md",
							Content: []byte("---\nname: Review Changes\ndescription: Review\n---\n$ARGUMENTS\n"),
						},
						{
							Path:       "scripts/check.sh",
							Content:    []byte("#!/bin/sh\nexit 99\n"),
							Executable: true,
						},
						{
							Path:    "assets/data.bin",
							Content: data,
						},
					},
				},
			},
		}})
		if err != nil {
			t.Fatal(err)
		}

		observed := make(map[string]state.Snapshot)

		for _, file := range compilation.Files {
			observed[file.Path] = state.Snapshot{}
		}

		result, err := planning.Reconcile(compilation, planning.Ownership{}, observed, nil, nil)
		if err != nil {
			t.Fatal(err)
		}

		result.Client = implementation.Definition().Client

		for _, details := range []bool{false, true} {
			for _, width := range []int{32, 100} {
				var output bytes.Buffer
				view := newPresenter(&output, Terminal{Width: width}, "never", true)
				view.details = details
				view.plan("plan", "", manifest.DefaultPath, result)
				actual := output.String()
				joined := strings.Join(strings.Fields(actual), " ")

				if strings.ContainsAny(actual, "\x1b\u202e\x00\xff") || !strings.Contains(joined, "Skill") || !strings.Contains(joined, "Review Changes") || !strings.Contains(joined, "pre-approves Read Grep") {
					t.Fatalf("missing or unsafe skill review: %q", actual)
				}

				if !details {
					if !strings.Contains(joined, "invoke /Review Changes") || strings.Contains(actual, "source") || strings.Contains(actual, "sha256=") {
						t.Fatalf("compact view lost invocation or leaked technical fields: %s", actual)
					}

					tree, _, _ := strings.Cut(actual, "Next: ")

					for _, line := range strings.Split(tree, "\n") {
						if ansi.StringWidth(line) > width {
							t.Fatalf("skill tree exceeds %d columns: %q", width, line)
						}
					}

					continue
				}

				for _, want := range []string{"source skills/source", "output .", "MIT", "Git required.", "metadata", "scripts/check.sh (executable)", "binary, 3 bytes"} {
					if !strings.Contains(joined, want) {
						t.Fatalf("missing %q in skill review: %s", want, actual)
					}
				}

				// Hashes can wrap at narrow widths; all digits must remain visible.
				if !strings.Contains(strings.Join(strings.Fields(actual), ""), fmt.Sprintf("sha256=%x", sha256.Sum256(data))) {
					t.Fatalf("binary review lost integrity information: %s", actual)
				}
			}
		}
	}
}

func TestSkillReviewDistinguishesEmptyFromOmittedAllowedTools(t *testing.T) {
	empty := ""

	for _, test := range []struct {
		name         string
		allowedTools *string
		want         bool
	}{
		{
			name:         "empty",
			allowedTools: &empty,
			want:         true,
		},
		{
			name: "omitted",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			compilation, err := claudecode.Adapter{}.Compile(spec.Setup{Skills: map[string]spec.Skill{
				"review": {
					Metadata: spec.SkillMetadata{
						Name:         "review",
						Description:  "Review changes.",
						AllowedTools: test.allowedTools,
					},
					Source: spec.SkillSource{
						Path: "skills/review",
						Files: []spec.SkillFile{{
							Path:    "SKILL.md",
							Content: []byte("---\nname: review\ndescription: Review changes.\n---\n"),
						}},
					},
				},
			}})
			if err != nil {
				t.Fatal(err)
			}

			observed := make(map[string]state.Snapshot)

			for _, file := range compilation.Files {
				observed[file.Path] = state.Snapshot{}
			}

			result, err := planning.Reconcile(compilation, planning.Ownership{}, observed, nil, nil)
			if err != nil {
				t.Fatal(err)
			}

			result.Client = claudecode.Adapter{}.Definition().Client

			var output bytes.Buffer

			view := newPresenter(&output, Terminal{Width: 100}, "never", true)
			view.plan("plan", "", manifest.DefaultPath, result)

			joined := strings.Join(strings.Fields(output.String()), " ")

			if got := strings.Contains(joined, "pre-approves none"); got != test.want || (!test.want && strings.Contains(joined, "pre-approves")) {
				t.Fatalf("pre-approves none shown = %v, want %v: %s", got, test.want, output.String())
			}
		})
	}
}
