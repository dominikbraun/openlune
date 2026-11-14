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

func TestSkillPlanApplyVerifyAndRetainedReview(t *testing.T) {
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

			for _, details := range []bool{false, true} {
				var stdout, stderr bytes.Buffer
				args := []string{"plan", "--client", clientID}

				if details {
					args = append(args, "--details")
				}

				code := cli.Run(context.Background(), args, root, app, cli.Options{
					Output:      &stdout,
					ErrorOutput: &stderr,
				})

				if code != 0 || !strings.Contains(stdout.String(), "Skill review") || strings.Contains(stdout.String(), "rendering preview") || !strings.Contains(stdout.String(), "Next: openlune apply") {
					t.Fatalf("plan exit = %d, stdout = %s, stderr = %s", code, &stdout, &stderr)
				}

				if details && (!strings.Contains(stdout.String(), "File mapping") || !strings.Contains(stdout.String(), "0644 for new files") || !strings.Contains(stdout.String(), "session")) {
					t.Fatalf("missing technical skill review: %s", &stdout)
				}
			}

			for _, command := range []string{"apply", "verify"} {
				var stdout, stderr bytes.Buffer
				args := []string{command, "--client", clientID}

				if command == "apply" {
					args = append(args, "--yes")
				}

				code := cli.Run(context.Background(), args, root, app, cli.Options{
					Output:      &stdout,
					ErrorOutput: &stderr,
				})

				if code != 0 {
					t.Fatalf("%s failed: exit = %d, stdout = %s, stderr = %s", command, code, &stdout, &stderr)
				}
			}

			before := snapshot(t, root)
			var stdout, stderr bytes.Buffer
			if code := cli.Run(context.Background(), []string{"apply", "--yes"}, root, app, cli.Options{
				Output:      &stdout,
				ErrorOutput: &stderr,
			}); code != 0 || !equalSnapshots(before, snapshot(t, root)) {
				t.Fatalf("unchanged skill apply: %s, %s", &stdout, &stderr)
			}

			content = bytes.ReplaceAll(content, []byte("\nskills:\n  review: {source: skills/review}\n"), nil)
			if err := os.WriteFile(manifestPath, content, 0600); err != nil {
				t.Fatal(err)
			}

			for _, details := range []bool{false, true} {
				stdout.Reset()
				stderr.Reset()
				args := []string{"plan"}

				if details {
					args = append(args, "--details")
				}

				code := cli.Run(context.Background(), args, root, app, cli.Options{
					Output:      &stdout,
					ErrorOutput: &stderr,
				})
				text := strings.Join(strings.Fields(stdout.String()), " ")
				if code != 0 || !strings.Contains(text, "Retained skill") || !strings.Contains(text, "discoverable") {
					t.Fatalf("retained skill is missing from review: %s, %s", &stdout, &stderr)
				}
			}
		})
	}
}
