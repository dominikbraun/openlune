package application_test

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
)

// untracked lists what Git reports in the checkout besides the manifest and
// its sources.
func untracked(t *testing.T, root string) []string {
	t.Helper()
	command := exec.Command("git", "status", "--porcelain", "--untracked-files=all")
	command.Dir = root

	output, err := command.Output()
	if err != nil {
		t.Fatalf("git status: %v", err)
	}

	var names []string

	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		if name := strings.TrimPrefix(line, "?? "); name != "" && !strings.HasPrefix(name, "openlune/") {
			names = append(names, name)
		}
	}

	return names
}

// Git reports only what the repository commits: the listed client's outputs.
// The contributor's own client, a document holding its entries and OpenLune's
// records stay out, and so does everything once the manifest commits nothing.
func TestApplyKeepsLocalOutputsOutOfGit(t *testing.T) {
	path := os.Getenv("PATH")
	root := committedFixture(t, "[claude-code]", "mcp:\n  docs:\n    transport: http\n    url: https://docs.example.invalid/mcp\n")
	t.Setenv("PATH", path)

	if output, err := exec.Command("git", "init", "--quiet", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, output)
	}

	applier := application.Service{Planner: planner(t)}

	result, err := applier.Apply(ctx, request(root, client.GrokBuild))
	if err != nil {
		t.Fatal(err)
	}

	if !result.ExclusionsChanged {
		t.Fatal("apply did not report the exclusions it changed")
	}

	if reported := untracked(t, root); !slices.Equal(reported, []string{".claude/agents/reviewer.md", ".mcp.json", "CLAUDE.md"}) {
		t.Fatalf("Git reports %q", reported)
	}

	// An unchanged apply writes nothing.
	if result, err := applier.Apply(ctx, request(root, client.GrokBuild)); err != nil || result.ExclusionsChanged {
		t.Fatalf("unchanged apply: %+v, %v", result, err)
	}

	manifest := strings.Replace(string(read(t, root, "openlune/manifest.yaml")), "commit: [claude-code]\n", "", 1)
	write(t, root, "openlune/manifest.yaml", []byte(manifest))

	if _, err := applier.Apply(ctx, request(root, client.ClaudeCode)); err != nil {
		t.Fatal(err)
	}

	if reported := untracked(t, root); len(reported) != 0 {
		t.Fatalf("Git reports %q in a repository that commits nothing", reported)
	}
}
