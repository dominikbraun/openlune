package application_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/planning"
)

func TestOtherClientInstructionContentChangesDuringReviewDoNotBlockApply(t *testing.T) {
	root := fixture(t)
	write(t, root, "CLAUDE.md", []byte("Other client instructions before review.\n"))
	req := request(root, client.Copilot)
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

				symlinkOrSkip(t, target, filepath.Join(root, name))
			case "unreadable file":
				write(t, root, name, []byte("Other client instructions.\n"))
				if err := os.Chmod(filepath.Join(root, name), 0); err != nil {
					t.Fatal(err)
				}
			case "outside parent":
				name = ".claude/CLAUDE.md"
				symlinkOrSkip(t, outside, filepath.Join(root, ".claude"))
			case "non-directory parent":
				if runtime.GOOS == "windows" {
					t.Skip("Windows reports a path below a regular file as missing, so nothing can be loaded or reported")
				}

				name = ".claude/CLAUDE.md"
				write(t, root, ".claude", []byte("A regular file.\n"))
			}

			planner := planner(t)
			preview := plan(t, planner, root, client.Copilot)
			notices := strings.Join(preview.Notices, "\n")
			if !strings.Contains(notices, "Instructions at "+name) || !strings.Contains(notices, "may also load them") {
				t.Fatal("other client's discovery path was not reported", notices)
			}

			if _, observed := preview.Observed[name]; observed {
				t.Fatal("unrelated instructions were read as a writable snapshot")
			}

			if _, err := (application.Service{Planner: planner}).Apply(ctx, request(root, client.Copilot)); err != nil {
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
