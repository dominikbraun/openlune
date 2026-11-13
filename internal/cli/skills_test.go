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

func TestSkillWorkflowReportsImplementationGap(t *testing.T) {
	for _, clientID := range []string{"copilot-cli", "claude-code"} {
		t.Run(clientID, func(t *testing.T) {
			root, app := workflow(t)
			skillRoot := filepath.Join(root, "openlune/skills/review")

			if err := os.MkdirAll(skillRoot, 0700); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(filepath.Join(skillRoot, "SKILL.md"), []byte("---\nname: review\ndescription: Review changes.\n---\n"), 0600); err != nil {
				t.Fatal(err)
			}

			manifestPath := filepath.Join(root, "openlune/manifest.yaml")
			content, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}

			content = append(content, []byte("\nskills:\n  review: {source: skills/review}\n")...)

			if err := os.WriteFile(manifestPath, content, 0600); err != nil {
				t.Fatal(err)
			}

			for _, command := range []string{"plan", "apply", "verify"} {
				var stdout, stderr bytes.Buffer
				args := []string{command, "--client", clientID}

				if command == "apply" {
					args = append(args, "--yes")
				}

				code := cli.Run(context.Background(), args, root, app, cli.Options{
					Output:      &stdout,
					ErrorOutput: &stderr,
				})

				if code != 1 || !strings.Contains(stderr.String(), "skill rendering is not implemented") {
					t.Fatalf("%s exit = %d, stdout = %s, stderr = %s", command, code, &stdout, &stderr)
				}

				for name := range snapshot(t, root) {
					if strings.HasPrefix(name, ".github/") || strings.HasPrefix(name, ".claude/") || name == "CLAUDE.md" || name == ".openlune/ownership.json" {
						t.Fatalf("%s published partial configuration: %s", command, name)
					}
				}
			}
		})
	}
}
