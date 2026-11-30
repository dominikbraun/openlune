package gitexclude_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/gitexclude"
)

func git(t *testing.T, directory string, arguments ...string) string {
	t.Helper()
	command := exec.Command("git", arguments...)
	command.Dir = directory

	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", arguments, err, output)
	}

	return strings.TrimSpace(string(output))
}

// repository creates a repository with one commit, which worktrees need.
func repository(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "main")
	git(t, filepath.Dir(root), "init", "--quiet", root)
	git(t, root, "-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "--quiet", "--allow-empty", "--message", "init")

	return root
}

func ignored(t *testing.T, directory, name string) bool {
	t.Helper()
	command := exec.Command("git", "check-ignore", "--quiet", "--", name)
	command.Dir = directory
	err := command.Run()

	if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
		return false
	}
	if err != nil {
		t.Fatalf("git check-ignore %s: %v", name, err)
	}

	return true
}

func update(t *testing.T, directory string, paths ...string) bool {
	t.Helper()
	changed, err := gitexclude.Update(t.Context(), directory, paths)
	if err != nil {
		t.Fatal(err)
	}

	return changed
}

func TestCheckoutsSharingAnExcludeFileKeepTheirOwnBlocks(t *testing.T) {
	root := repository(t)
	worktree := filepath.Join(filepath.Dir(root), "linked")
	git(t, root, "worktree", "add", "--quiet", worktree)

	exclude := git(t, root, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude")
	if err := os.MkdirAll(filepath.Dir(exclude), 0755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(exclude, []byte("*.log"), 0644); err != nil {
		t.Fatal(err)
	}

	if !update(t, root, "CLAUDE.md", ".mcp.json") {
		t.Fatal("a new block was not reported as a change")
	}

	update(t, worktree, "AGENTS.md")

	// Git applies every pattern of the shared file in each worktree.
	for _, name := range []string{"CLAUDE.md", ".mcp.json", "AGENTS.md", "debug.log"} {
		if !ignored(t, root, name) || !ignored(t, worktree, name) {
			t.Fatalf("%s is not ignored in both checkouts", name)
		}
	}

	if ignored(t, root, "docs/CLAUDE.md") {
		t.Fatal("a pattern matched below the checkout's root")
	}

	// Checkouts taking turns settle: neither rewrites the other's block or
	// moves its own.
	if update(t, root, "CLAUDE.md", ".mcp.json") || update(t, worktree, "AGENTS.md") {
		t.Fatal("an unchanged block was written again")
	}

	update(t, root)

	if ignored(t, root, "CLAUDE.md") || !ignored(t, root, "AGENTS.md") || !ignored(t, root, "debug.log") {
		t.Fatal("releasing one checkout's paths did not leave exactly the other lines")
	}

	// A removed checkout's block goes with the next update of another one.
	git(t, root, "worktree", "remove", "--force", worktree)
	update(t, root, "CLAUDE.md")

	if ignored(t, root, "AGENTS.md") || !ignored(t, root, "CLAUDE.md") || !ignored(t, root, "debug.log") {
		t.Fatal("the removed checkout's block was not dropped alone")
	}
}

func TestPatternsMatchExactPathsBelowASubdirectoryRoot(t *testing.T) {
	root := repository(t)
	nested := filepath.Join(root, "example")
	if err := os.Mkdir(nested, 0755); err != nil {
		t.Fatal(err)
	}

	paths := []string{"CLAUDE.md", "skills/notes [1].md", "skills/all*.md", "skills/one?.md", "skills/trailing ", "#hash.md", "!bang.md"}
	update(t, nested, paths...)
	update(t, root, "AGENTS.md")

	for _, name := range paths {
		if !ignored(t, nested, name) {
			t.Fatalf("%q is not ignored", name)
		}
	}

	// Each root has a block, and no pattern reaches past its exact path.
	for _, name := range []string{"CLAUDE.md", "example/AGENTS.md", "example/skills/notes 1.md", "example/skills/allowed.md", "example/skills/one.md", "example/skills/trailing"} {
		if ignored(t, root, name) {
			t.Fatalf("%q is ignored", name)
		}
	}

	if !ignored(t, root, "AGENTS.md") {
		t.Fatal("the repository root lost its block")
	}
}

func TestUpdateLeavesWhatItCannotOwn(t *testing.T) {
	t.Run("outside a repository", func(t *testing.T) {
		directory := t.TempDir()
		// Keep Git from finding a repository that happens to hold the
		// temporary directory.
		t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(directory))

		if update(t, directory, "CLAUDE.md") {
			t.Fatal("reported a change without a repository")
		}

		if entries, err := os.ReadDir(directory); err != nil || len(entries) != 0 {
			t.Fatalf("directory entries = %v, %v", entries, err)
		}
	})

	t.Run("cancelled", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(t.Context())
		cancel()

		if _, err := gitexclude.Update(cancelled, repository(t), []string{"CLAUDE.md"}); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v", err)
		}
	})

	t.Run("unfinished block", func(t *testing.T) {
		root := repository(t)
		exclude := filepath.Join(root, ".git", "info", "exclude")
		content := "*.log\n# openlune:begin " + filepath.ToSlash(root) + "\n/CLAUDE.md\n"

		if err := os.MkdirAll(filepath.Dir(exclude), 0755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(exclude, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}

		if _, err := gitexclude.Update(t.Context(), root, []string{"AGENTS.md"}); err == nil || !strings.Contains(err.Error(), "# openlune:end") {
			t.Fatalf("error = %v", err)
		}

		if after, err := os.ReadFile(exclude); err != nil || string(after) != content {
			t.Fatalf("exclude file = %q, %v", after, err)
		}
	})
}
