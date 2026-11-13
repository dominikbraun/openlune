package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/dominikbraun/openlune/internal/cli"
)

func TestNativeNamesAndLiteralPromptsWorkflow(t *testing.T) {
	for _, clientID := range []string{"copilot-cli", "claude-code"} {
		t.Run(clientID, func(t *testing.T) {
			root, app := workflow(t)
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}

			app.Planner.Executable = executable
			app.Applier.Planner = app.Planner
			app.Verifier.Planner = app.Planner
			command, _ := json.Marshal(executable)
			serverName, _ := json.Marshal(strings.Repeat("My_Server_", 10))
			write := func(name, content string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}

			prompt := "\ufeff\n---\r\nname: This is prompt text\r\ntools: [execute]\r\n---\r\nReview.\r\n"
			write("openlune/agents/reviewer.md", prompt)
			otherInstructions := "CLAUDE.md"
			agentPath := ".github/agents/reviewer.agent.md"
			if clientID == "claude-code" {
				otherInstructions = ".github/copilot-instructions.md"
				agentPath = ".claude/agents/reviewer.md"
			}

			if err := os.MkdirAll(filepath.Dir(filepath.Join(root, otherInstructions)), 0700); err != nil {
				t.Fatal(err)
			}

			write(otherInstructions, "Unmanaged guidance.\n")
			var stdout, stderr bytes.Buffer
			run := func(args ...string) {
				t.Helper()
				stdout.Reset()
				stderr.Reset()

				if code := cli.Run(context.Background(), args, root, app, cli.Options{
					Output:      &stdout,
					ErrorOutput: &stderr,
				}); code != 0 {
					t.Fatalf("%v failed: %s\n%s", args, &stdout, &stderr)
				}
			}

			for _, name := range []string{"Security Auditor", strings.Repeat("界", 256)} {
				encodedName, _ := json.Marshal(name)
				write("openlune/manifest.yaml", fmt.Sprintf(`version: "0.1"
agents:
  reviewer:
    name: %s
    description: Review.
    instructions: agents/reviewer.md
mcp:
  server:
    name: %s
    transport: stdio
    command: %s
`, encodedName, serverName, command))
				run("plan", "--client", clientID)
				if !strings.Contains(stdout.String(), otherInstructions) {
					t.Fatal("missing discovery disclosure", &stdout)
				}

				run("apply", "--yes")
				native, err := os.ReadFile(filepath.Join(root, agentPath))
				if err != nil {
					t.Fatal(err)
				}
				frontmatter, body, found := strings.Cut(strings.TrimPrefix(string(native), "---\n"), "---\n\n")
				var metadata struct {
					Name string `yaml:"name"`
				}
				if !found || yaml.Unmarshal([]byte(frontmatter), &metadata) != nil || metadata.Name != name || body != prompt {
					t.Fatalf("native name or prompt changed: %s", native)
				}

				run("verify")
				before := snapshot(t, root)
				run("apply", "--yes")
				if !equalSnapshots(before, snapshot(t, root)) {
					t.Fatal("repeat apply changed files")
				}
				if content, err := os.ReadFile(filepath.Join(root, otherInstructions)); err != nil || string(content) != "Unmanaged guidance.\n" {
					t.Fatal("unmanaged instructions changed", err)
				}
			}
		})
	}
}
