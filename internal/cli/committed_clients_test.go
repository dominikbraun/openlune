package cli_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/cli"
)

func TestCommittedClientsRunWithoutAChoice(t *testing.T) {
	root, app := workflow(t)
	manifestPath := filepath.Join(root, "openlune/manifest.yaml")
	content, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(manifestPath, append(content, "commit: [claude-code, codex]\n"...), 0600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	run := func(args ...string) int {
		stdout.Reset()
		stderr.Reset()

		// An interactive run that prompted would read EOF and fail.
		return cli.Run(context.Background(), args, root, app, cli.Options{
			Output:      &stdout,
			ErrorOutput: &stderr,
			Interactive: true,
		})
	}

	if run("plan") != 0 || !strings.Contains(stdout.String(), "OpenLune plan · Claude Code and Codex") || strings.Contains(stderr.String(), "Which") {
		t.Fatal("plan of committed clients", &stdout, &stderr)
	}

	if run("apply", "--yes") != 1 || !strings.Contains(stderr.String(), "1 deviation needs acceptance (agent reviewer)") {
		t.Fatal("apply wrote a deviating client's outputs without acceptance", &stdout, &stderr)
	}

	if run("apply", "--yes", "--deviate") != 0 || strings.Count(stdout.String(), "OpenLune apply") != 1 || !strings.Contains(stdout.String(), "Setup applied for Claude Code and Codex.") {
		t.Fatal("one reviewed apply for both clients", &stdout, &stderr)
	}

	if _, err := os.Stat(filepath.Join(root, ".openlune/selection.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("a run without a choice saved one", err)
	}

	if run("check") != 0 || strings.Contains(stdout.String(), "✗") {
		t.Fatal("check of committed outputs in place", &stdout, &stderr)
	}

	// A clone without local records only records what is in place, which
	// needs no approval.
	if err := os.RemoveAll(filepath.Join(root, ".openlune")); err != nil {
		t.Fatal(err)
	}

	if run("verify") != 0 {
		t.Fatal("verify of committed outputs without records", &stdout, &stderr)
	}

	stdout.Reset()
	stderr.Reset()

	if cli.Run(context.Background(), []string{"apply"}, root, app, cli.Options{
		Output:      &stdout,
		ErrorOutput: &stderr,
	}) != 0 || !strings.Contains(stdout.String(), "✓ Up to date.") || strings.Contains(stdout.String(), "Setup applied") {
		t.Fatal("recording committed outputs asked for approval", &stdout, &stderr)
	}

	if _, err := os.Stat(filepath.Join(root, ".openlune/ownership.json")); err != nil {
		t.Fatal("apply did not record the outputs in place", err)
	}

	if err := os.WriteFile(filepath.Join(root, "CLAUDE.md"), []byte("hand-written\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if run("plan") != 0 || !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), "! Replaces CLAUDE.md, which this checkout has no record of writing.") {
		t.Fatal("plan did not name the unrecorded content it replaces", &stdout, &stderr)
	}

	// Nobody in this checkout accepted the deviation of the outputs in place.
	if !strings.Contains(stdout.String(), "Deviation: Codex cannot restrict") || strings.Contains(stdout.String(), "Accepted deviation") {
		t.Fatal("plan called a committed deviation accepted", &stdout, &stderr)
	}

	if run("check") != 1 || !strings.Contains(stdout.String(), "✗ claude-code  CLAUDE.md differs from the manifest\n") || !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), "Undo direct edits to generated files: change the manifest's sources instead, then run openlune apply and commit the result.") {
		t.Fatal("check did not fail on a directly edited generated file", &stdout, &stderr)
	}

	server := "mcp:\n  probe:\n    transport: stdio\n    command: probe-mcp\n    initialize:\n      command: probe-mcp\n"
	if err := os.WriteFile(manifestPath, append(content, ("commit: [claude-code, codex]\n"+server)...), 0600); err != nil {
		t.Fatal(err)
	}

	if run("check") != 1 || !strings.Contains(stdout.String(), "✗ codex        .codex/config.toml entry probe is missing\n") || !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), "! MCP server probe: initialize has no effect without OpenLune;") {
		t.Fatal("check did not name a missing entry and the server's unused declarations", &stdout, &stderr)
	}

	if err := os.WriteFile(filepath.Join(root, ".mcp.json"), []byte("{\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if run("check") != 1 || !strings.Contains(stdout.String(), "✗ claude-code  .mcp.json cannot be read as Claude Code's format: ") || strings.Contains(stdout.String(), "rejected") {
		t.Fatal("check did not name a committed file it cannot read", &stdout, &stderr)
	}
}

// Copilot and Claude Code share .mcp.json and Codex and Antigravity share
// AGENTS.md, so the run writes each once, for the first of them. Every
// client's section still shows its output as the run changes it.
func TestCommittedClientsShowSharedOutputsTheRunWrites(t *testing.T) {
	root, app := workflow(t)
	manifest := "version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\nmcp:\n  probe:\n    transport: stdio\n    command: probe-mcp\ncommit: [copilot, claude-code, codex, antigravity]\n"
	if err := os.WriteFile(filepath.Join(root, "openlune/manifest.yaml"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	run := func(args ...string) int {
		stdout.Reset()
		stderr.Reset()

		return cli.Run(context.Background(), args, root, app, cli.Options{
			Output:      &stdout,
			ErrorOutput: &stderr,
		})
	}

	if run("verify") != 1 || strings.Contains(stdout.String(), "✓") {
		t.Fatal("verify marked an output nothing wrote yet as matching", &stdout, &stderr)
	}

	if run("apply", "--yes") != 0 {
		t.Fatal("apply", &stdout, &stderr)
	}

	for _, hint := range []string{"Check the MCP server connections in GitHub Copilot.", "Run /mcp in Claude Code", "Check the MCP server connections in Codex.", "Check the MCP server connections in Antigravity."} {
		if !strings.Contains(stdout.String(), hint) {
			t.Fatalf("apply does not say %q\n%s", hint, &stdout)
		}
	}
}
