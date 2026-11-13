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

	"github.com/dominikbraun/openlune/internal/cli"
)

func TestCopilotEmptyToolsWorkflow(t *testing.T) {
	root, app := workflow(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	app.Planner.Executable = executable
	app.Applier.Planner = app.Planner
	app.Verifier.Planner = app.Planner
	command, _ := json.Marshal(executable)
	var stdout, stderr bytes.Buffer
	run := func(args ...string) {
		t.Helper()
		stdout.Reset()
		stderr.Reset()

		if code := cli.Run(context.Background(), append(args, "--details"), root, app, cli.Options{
			Output:      &stdout,
			ErrorOutput: &stderr,
		}); code != 0 {
			t.Fatalf("%v failed: %s\n%s", args, &stdout, &stderr)
		}
	}

	for _, empty := range []bool{false, true, false} {
		capabilities, exposure := "", ""
		if empty {
			capabilities = "    capabilities: []\n"
			exposure = "    tools: []\n"
		}

		manifest := fmt.Sprintf(`version: "0.1"
agents:
  reviewer:
    description: Review.
    instructions: agents/reviewer.md
%smcp:
  echo:
    transport: stdio
    command: %s
%s`, capabilities, command, exposure)
		if err := os.WriteFile(filepath.Join(root, "openlune/manifest.yaml"), []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}

		run("plan", "--client", "copilot-cli")
		preview := strings.Join(strings.Fields(stdout.String()), " ")
		if empty && (!strings.Contains(preview, "Exposure []") || !strings.Contains(preview, "Capabilities []") || !strings.Contains(preview, "runtime behavior remains unqualified")) {
			t.Fatalf("plan lost empty tool selections or runtime disclosure: %s", &stdout)
		}

		run("apply", "--yes")
		agent, err := os.ReadFile(filepath.Join(root, ".github/agents/reviewer.agent.md"))
		if err != nil {
			t.Fatal(err)
		}

		if strings.Contains(string(agent), "tools:") != empty || empty && !strings.Contains(string(agent), "tools: []") {
			t.Fatalf("incorrect agent tools (empty=%v): %s", empty, agent)
		}

		content, err := os.ReadFile(filepath.Join(root, ".mcp.json"))
		if err != nil {
			t.Fatal(err)
		}

		var native struct {
			Servers map[string]struct {
				Tools []string `json:"tools"`
			} `json:"mcpServers"`
		}
		if err := json.Unmarshal(content, &native); err != nil {
			t.Fatal(err)
		}

		tools := native.Servers["echo"].Tools
		if empty && (tools == nil || len(tools) != 0) || !empty && (len(tools) != 1 || tools[0] != "*") {
			t.Fatalf("incorrect MCP exposure (empty=%v): %s", empty, content)
		}

		run("verify")
		before := snapshot(t, root)
		run("apply", "--yes")
		if !equalSnapshots(before, snapshot(t, root)) {
			t.Fatal("unchanged apply modified configuration")
		}

		run("plan")
		if !strings.Contains(stdout.String(), "No configuration changes") {
			t.Fatalf("workflow did not converge: %s", &stdout)
		}
	}
}
