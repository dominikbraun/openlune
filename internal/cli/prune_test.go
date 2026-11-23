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

func TestPruneIsReviewedAndOptIn(t *testing.T) {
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

	if err := os.WriteFile(filepath.Join(root, "openlune/manifest.yaml"), []byte("version: \"0.1\"\ninstructions:\n  source: instructions.md\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if run("plan") != 0 || !strings.Contains(review(), "Kept .claude/agents/reviewer.md from an earlier declaration of agent reviewer; clients can still discover it. Remove it with apply --prune.") {
		t.Fatal("plan without --prune lost the kept notice", &stdout, &stderr)
	}

	if run("plan", "--prune") != 0 {
		t.Fatal(&stderr)
	}

	for _, want := range []string{"· Instructions", "- Agent reviewer", "remove .claude/agents/reviewer.md", "1 to remove · 1 unchanged", "Next: openlune apply --prune"} {
		if !strings.Contains(review(), want) {
			t.Fatalf("missing %q: %s", want, &stdout)
		}
	}

	if strings.Contains(review(), "Kept") {
		t.Fatal("pruning plan still reports the output as kept", &stdout)
	}

	// Neither review nor an approved apply without the flag removes anything.
	if run("apply", "--yes") != 0 {
		t.Fatal(&stderr)
	}

	if _, err := os.Stat(agent); err != nil {
		t.Fatal("--yes without --prune removed an output", err)
	}

	if run("apply", "--prune") == 0 || !strings.Contains(stderr.String(), "noninteractive apply requires --yes") {
		t.Fatal("removal was applied without approval", &stdout, &stderr)
	}

	if _, err := os.Stat(agent); err != nil {
		t.Fatal("unapproved prune removed an output", err)
	}

	if run("apply", "--prune", "--yes", "--details") != 0 || !strings.Contains(review(), "- .claude/agents/reviewer.md") || !strings.Contains(review(), "1 file removed") {
		t.Fatal(&stdout, &stderr)
	}

	if _, err := os.Stat(agent); !os.IsNotExist(err) {
		t.Fatal("approved prune kept the output", err)
	}

	if run("apply", "--prune") != 0 || !strings.Contains(review(), "✓ Up to date.") {
		t.Fatal("repeated prune asked for approval or found work", &stdout, &stderr)
	}

	if run("verify") != 0 || strings.Contains(review(), "reviewer") {
		t.Fatal("verify reports the pruned output", &stdout, &stderr)
	}

	if run("verify", "--prune") != 2 {
		t.Fatal("verify accepted --prune")
	}
}
