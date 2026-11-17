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
	for _, id := range []string{"copilot", "claude-code", "codex", "antigravity", "cursor"} {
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

			run("plan", "--client", id, "--manifest", "openlune/all-clients.yaml", "--plain")
			if !strings.Contains(stdout.String(), id) {
				t.Fatalf("selected client missing from plan: %s", &stdout)
			}

			run("apply", "--yes", "--plain")
			handoff := map[string]string{
				"copilot":     "Check MCP connections in Copilot.",
				"codex":       "Check MCP connections in Codex.",
				"claude-code": "Use /mcp in Claude Code",
				"antigravity": "Check MCP connections in Antigravity.",
				"cursor":      "Open Tools & MCP in Cursor settings",
			}
			if !strings.Contains(stdout.String(), handoff[id]) {
				t.Fatalf("client handoff missing: %s", &stdout)
			}

			before := snapshot(t, root)
			run("verify", "--plain")
			run("apply", "--yes", "--plain")
			if !strings.Contains(stdout.String(), "Declared environment configuration is unchanged.") {
				t.Fatalf("unchanged client apply did not converge: %s", &stdout)
			}

			if !reflect.DeepEqual(before, snapshot(t, root)) {
				t.Fatal("unchanged apply or verify wrote files")
			}
		})
	}
}
