package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/cli"
)

func TestRemovalIsReviewedAndApproved(t *testing.T) {
	root, app := workflow(t)
	agent := filepath.Join(root, ".claude/agents/reviewer.md")
	var stdout, stderr bytes.Buffer
	run := func(args ...string) int {
		stdout.Reset()
		stderr.Reset()

		return cli.Run(context.Background(), append(args, "--client", "claude-code"), root, app, cli.Options{
			Output:      &stdout,
			ErrorOutput: &stderr,
		})
	}
	review := func() string { return strings.Join(strings.Fields(stdout.String()), " ") }

	if run("apply", "--yes") != 0 {
		t.Fatal(&stderr)
	}

	if err := os.WriteFile(filepath.Join(root, "openlune/manifest.yaml"), []byte("version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if run("plan") != 0 {
		t.Fatal(&stderr)
	}

	for _, want := range []string{"· Instructions", "- Agent reviewer", "remove .claude/agents/reviewer.md", "1 to remove · 1 unchanged", "Next: openlune apply"} {
		if !strings.Contains(review(), want) {
			t.Fatalf("missing %q: %s", want, &stdout)
		}
	}

	if run("verify") == 0 || !strings.Contains(review(), "no longer declared") {
		t.Fatal("verify did not report the pending removal", &stdout, &stderr)
	}

	if run("apply") == 0 || !strings.Contains(stderr.String(), "noninteractive apply requires --yes") {
		t.Fatal("removal was applied without approval", &stdout, &stderr)
	}

	if _, err := os.Stat(agent); err != nil {
		t.Fatal("review or an unapproved apply removed an output", err)
	}

	if run("apply", "--yes", "--details") != 0 || !strings.Contains(review(), "- .claude/agents/reviewer.md") || !strings.Contains(review(), "1 file removed") {
		t.Fatal(&stdout, &stderr)
	}

	if _, err := os.Stat(agent); !os.IsNotExist(err) {
		t.Fatal("approved apply kept the output", err)
	}

	if run("apply") != 0 || !strings.Contains(review(), "✓ Up to date.") {
		t.Fatal("repeated apply asked for approval or found work", &stdout, &stderr)
	}

	if run("verify") != 0 || strings.Contains(review(), "reviewer") {
		t.Fatal("verify reports the removed output", &stdout, &stderr)
	}
}
