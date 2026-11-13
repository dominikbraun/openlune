package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilotcli"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

func TestSkillReviewMetadataMappingsAndBinaryFiles(t *testing.T) {
	license, compatibility := "MIT", "Git required."
	data := []byte{'\x00', '\xff', 'a'}

	for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		compilation, err := implementation.Compile(spec.Setup{Skills: map[string]spec.Skill{
			"review-id": {
				Metadata: spec.SkillMetadata{
					Name:          "Review Changes",
					Description:   "Review 日本語 changes.\x1b[2J",
					License:       &license,
					Compatibility: &compatibility,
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

		result, err := planning.Reconcile(compilation, planning.Ownership{}, observed, nil)
		if err != nil {
			t.Fatal(err)
		}

		result.Client = implementation.Definition().Identity.Client

		for _, details := range []bool{false, true} {
			for _, width := range []int{32, 100} {
				var output bytes.Buffer
				view := newPresenter(&output, Terminal{Width: width}, "never", true)
				view.details = details
				view.plan("plan", "", manifest.DefaultPath, result)
				actual := output.String()
				joined := strings.Join(strings.Fields(actual), " ")

				if strings.ContainsAny(actual, "\x1b\u202e\x00\xff") || !strings.Contains(joined, "Skill") || !strings.Contains(joined, "Review Changes") {
					t.Fatalf("missing or unsafe skill review: %q", actual)
				}

				if !details {
					if !strings.Contains(joined, "client defaults") || strings.Contains(actual, "File mapping") || strings.Contains(actual, "sha256=") {
						t.Fatalf("compact view lost behavior or leaked technical fields: %s", actual)
					}

					tree, _, _ := strings.Cut(actual, "Next: ")

					for _, line := range strings.Split(tree, "\n") {
						if ansi.StringWidth(line) > width {
							t.Fatalf("skill tree exceeds %d columns: %q", width, line)
						}
					}

					continue
				}

				for _, want := range []string{"Source dir", "Native dir", "MIT", "Git required.", "Metadata", "File mapping", "0755 for new files", "0644 for new files", "Owner execute", "binary supporting file", "runtime-unqualified", "session"} {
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
