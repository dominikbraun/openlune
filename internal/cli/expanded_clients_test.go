package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/cli"
)

func TestExpandedClientsPlanApplyVerifyAndSavedSelection(t *testing.T) {
	for _, id := range []string{"copilot", "claude-code", "codex", "antigravity", "grok-build"} {
		t.Run(id, func(t *testing.T) {
			root, app := workflow(t)
			manifestPath := filepath.Join(root, "openlune/all-clients.yaml")
			content, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}

			content = append(content, []byte("mcp:\n  remote:\n    transport: http\n    url: https://mcp.example.invalid/mcp\n")...)
			if err := os.WriteFile(manifestPath, content, 0600); err != nil {
				t.Fatal(err)
			}

			var stdout, stderr bytes.Buffer
			run := func(arguments ...string) {
				t.Helper()
				stdout.Reset()
				stderr.Reset()
				if code := cli.Run(context.Background(), arguments, root, app, cli.Options{
					Output:      &stdout,
					ErrorOutput: &stderr,
				}); code != 0 {
					t.Fatalf("%s %v: code=%d, output=%s, error=%s", id, arguments, code, &stdout, &stderr)
				}
			}

			name := map[string]string{
				"copilot":     "GitHub Copilot",
				"codex":       "Codex",
				"claude-code": "Claude Code",
				"antigravity": "Antigravity",
				"grok-build":  "Grok Build",
			}[id]

			run("plan", "--client", id, "--manifest", "openlune/all-clients.yaml", "--plain")
			if !strings.Contains(stdout.String(), "OpenLune plan · "+name) {
				t.Fatalf("selected client missing from plan: %s", &stdout)
			}

			run("apply", "--yes", "--manifest", "openlune/all-clients.yaml", "--plain")
			handoff := "Check the MCP server connections in " + name + "."
			switch id {
			case "claude-code":
				handoff = "Run /mcp in Claude Code"
			case "grok-build":
				handoff = "Open Tools & MCP in Grok Build's settings"
			}

			if !strings.Contains(stdout.String(), handoff) {
				t.Fatalf("client handoff missing: %s", &stdout)
			}

			before := snapshot(t, root)
			run("verify", "--manifest", "openlune/all-clients.yaml", "--plain")
			run("apply", "--yes", "--manifest", "openlune/all-clients.yaml", "--plain")
			if !strings.Contains(stdout.String(), "✓ Up to date.") {
				t.Fatalf("unchanged client apply did not converge: %s", &stdout)
			}

			if !reflect.DeepEqual(before, snapshot(t, root)) {
				t.Fatal("unchanged apply or verify wrote files")
			}
		})
	}
}
