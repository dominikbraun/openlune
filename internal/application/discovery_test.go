package application_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/planning"
)

func TestOtherClientInstructionContentChangesDuringReviewDoNotBlockApply(t *testing.T) {
	root := fixture(t)
	write(t, root, "CLAUDE.md", []byte("Other client instructions before review.\n"))
	req := request(root, client.CopilotCLI)
	req.Confirm = func(context.Context, planning.Result) (bool, error) {
		write(t, root, "CLAUDE.md", []byte("Other client instructions changed during review.\n"))

		return true, nil
	}

	if _, err := (application.Service{Planner: planner(t)}).Apply(ctx, req); err != nil {
		t.Fatal("unrelated instruction contents blocked apply", err)
	}

	if string(read(t, root, "CLAUDE.md")) != "Other client instructions changed during review.\n" {
		t.Fatal("apply changed unrelated instructions")
	}
}

func TestOtherClientInstructionDiscoveryDoesNotAuthorizeReadsOrWrites(t *testing.T) {
	for _, kind := range []string{"contained symlink", "outside symlink", "dangling symlink", "unreadable file", "outside parent", "non-directory parent"} {
		t.Run(kind, func(t *testing.T) {
			root := fixture(t)
			name := "CLAUDE.md"
			outside := t.TempDir()
			write(t, outside, "CLAUDE.md", []byte("Unrelated outside instructions.\n"))

			switch kind {
			case "contained symlink", "outside symlink", "dangling symlink":
				target := "openlune/instructions.md"
				if kind == "outside symlink" {
					target = filepath.Join(outside, "CLAUDE.md")
				} else if kind == "dangling symlink" {
					target = "missing.md"
				}

				if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
					t.Fatal(err)
				}
			case "unreadable file":
				write(t, root, name, []byte("Other client instructions.\n"))
				if err := os.Chmod(filepath.Join(root, name), 0); err != nil {
					t.Fatal(err)
				}
			case "outside parent":
				name = ".claude/CLAUDE.md"
				if err := os.Symlink(outside, filepath.Join(root, ".claude")); err != nil {
					t.Fatal(err)
				}
			case "non-directory parent":
				name = ".claude/CLAUDE.md"
				write(t, root, ".claude", []byte("A regular file.\n"))
			}

			planner := planner(t)
			preview := plan(t, planner, root, client.CopilotCLI)
			disclosures := strings.Join(preview.Compilation.Disclosures, "\n")
			if !strings.Contains(disclosures, "Instructions at "+name) || !strings.Contains(disclosures, "discovery can overlap") {
				t.Fatal("other client's discovery path was not disclosed", disclosures)
			}

			if _, observed := preview.Observed[name]; observed {
				t.Fatal("unrelated instructions were read as a writable snapshot")
			}

			if _, err := (application.Service{Planner: planner}).Apply(ctx, request(root, client.CopilotCLI)); err != nil {
				t.Fatal("other client's discovery path blocked apply", err)
			}

			if string(read(t, outside, "CLAUDE.md")) != "Unrelated outside instructions.\n" {
				t.Fatal("outside instructions changed")
			}

			if strings.HasSuffix(kind, "symlink") {
				if _, err := os.Readlink(filepath.Join(root, name)); err != nil {
					t.Fatal("discovered symlink was replaced", err)
				}

				if _, err := planner.Plan(ctx, planning.Request{
					RepositoryRoot: root,
					Client:         client.ClaudeCode,
				}); err == nil || !strings.Contains(err.Error(), "unsafe path") {
					t.Fatalf("selected destination symlink was accepted: %v", err)
				}
			}
		})
	}
}
