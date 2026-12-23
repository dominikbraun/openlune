package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/antigravity"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/codex"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/adapter/grokbuild"
	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/cli"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/openlune"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/verification"
)

func workflow(t *testing.T, implementations ...adapter.Adapter) (string, *openlune.OpenLune) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", "")

	for file, content := range map[string]string{
		"openlune/instructions.md": `# Project guidance

Keep changes focused and explain the behavior they affect. Read existing code
before editing it. Preserve user-owned configuration and report unsupported
requirements clearly. Test meaningful outcomes in temporary repositories.
`,
		"openlune/agents/reviewer.md": `# Reviewer

Review the proposed changes for correctness, maintainability, and missing tests.
Read relevant files and search for affected callers. Report actionable findings
with file references and explain their impact. Do not modify project files.
`,
		"openlune/skills/repository-notes/SKILL.md": `---
name: repository-notes
description: Summarize repository changes when preparing a handoff or review.
---
# Repository notes

Summarize repository changes using the three-part outline: scope, behavior, checks.
`,
		"openlune/manifest.yaml": `version: "0.1"

instructions:
  project:
    source: instructions.md

agents:
  reviewer:
    description: Review changes for correctness and maintainability.
    instructions: agents/reviewer.md
    capabilities: [files.read, files.find, files.search]
`,
		"openlune/instructions-only.yaml": `version: "0.1"
instructions:
  project:
    source: instructions.md
`,
		"openlune/all-clients.yaml": `version: "0.1"
instructions:
  project:
    source: instructions.md
agents:
  reviewer:
    description: Review changes for correctness and maintainability.
    instructions: agents/reviewer.md
    clients:
      copilot:
        capabilities: [files.read, files.find, files.search]
      claude-code:
        capabilities: [files.read, files.find, files.search]
      antigravity:
        capabilities: [files.read, files.find, files.search]
skills:
  repository-notes:
    source: skills/repository-notes
`,
	} {
		path := filepath.Join(root, file)

		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	if len(implementations) == 0 {
		implementations = []adapter.Adapter{copilot.Adapter{}, claudecode.Adapter{}, codex.Adapter{}, antigravity.Adapter{}, grokbuild.Adapter{}}
	}

	registry, err := adapter.NewRegistry(implementations...)
	if err != nil {
		t.Fatal(err)
	}

	planner := planning.Service{
		Loader:   manifest.FileLoader{},
		Registry: registry,
	}
	app := &openlune.OpenLune{
		Planner:  planner,
		Applier:  application.Service{Planner: planner},
		Verifier: verification.Service{Planner: planner},
	}

	return root, app
}

func TestCLIOnboardingAndReadOnlyVerify(t *testing.T) {
	for _, id := range []string{"copilot", "claude-code"} {
		t.Run(id, func(t *testing.T) {
			root, app := workflow(t)
			var stdout, stderr bytes.Buffer
			run := func(args ...string) int {
				stdout.Reset()
				stderr.Reset()

				return cli.Run(context.Background(), append(args, "--details"), root, app, cli.Options{
					Output:      &stdout,
					ErrorOutput: &stderr,
				})
			}

			if run("plan") != 1 || !strings.Contains(stderr.String(), "no client selected") {
				t.Fatal("missing client silently selected", &stderr)
			}

			before := snapshot(t, root)

			if run("verify", "--client", id) != 1 || !strings.Contains(stdout.String(), "not applied yet") {
				t.Fatal("unapplied verify succeeded", &stdout, &stderr)
			}

			if !equalSnapshots(before, snapshot(t, root)) {
				t.Fatal("verify wrote local state")
			}

			if run("plan", "--client", id) != 0 {
				t.Fatal("plan failed", &stderr)
			}

			for _, want := range []string{"grants", "model client default", "effort client default"} {
				if !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), want) {
					t.Fatalf("plan omitted %q: %s", want, &stdout)
				}
			}

			beforeApply := snapshot(t, root)

			if run("apply") != 1 || !strings.Contains(stderr.String(), "pass --yes") {
				t.Fatal("noninteractive apply did not require approval", &stderr)
			}

			if !equalSnapshots(beforeApply, snapshot(t, root)) {
				t.Fatal("unconfirmed apply changed state/configuration")
			}

			if run("apply", "--yes") != 0 {
				t.Fatal("apply failed", &stdout, &stderr)
			}

			if run("verify") != 0 {
				t.Fatal("verify failed", &stderr)
			}

			if run("plan") != 0 || !strings.Contains(stdout.String(), "✓ Up to date.") || strings.Contains(stdout.String(), "Next:") {
				t.Fatal("CLI did not converge", &stdout, &stderr)
			}

			if run("apply") != 0 || !strings.Contains(stdout.String(), "✓ Up to date.") {
				t.Fatal("converged apply still asked for approval", &stdout, &stderr)
			}
		})
	}
}

func equalSnapshots(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}

	for name, content := range left {
		if actual, ok := right[name]; !ok || actual != content {
			return false
		}
	}

	return true
}

func TestCLIInteractiveSelectionAndConfirmation(t *testing.T) {
	for _, answer := range []string{"yes\n", "no\n", ""} {
		t.Run(strings.TrimSpace(answer), func(t *testing.T) {
			root, app := workflow(t)
			var stdout, stderr bytes.Buffer
			code := cli.Run(context.Background(), []string{"apply"}, root, app, cli.Options{
				Input:       strings.NewReader("claude-code\n" + answer),
				Output:      &stdout,
				ErrorOutput: &stderr,
				Interactive: true,
			})

			if answer == "yes\n" {
				if code != 0 {
					t.Fatal("interactive apply failed", &stderr)
				}
			} else {
				if code != 1 {
					t.Fatal("unapproved interactive apply succeeded")
				}

				if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); !os.IsNotExist(err) {
					t.Fatal("unapproved apply wrote configuration")
				}
			}
		})
	}
}

func TestCLIDeviationsNeedExplicitAcceptance(t *testing.T) {
	root, app := workflow(t)
	var stdout, stderr bytes.Buffer
	run := func(input string, arguments ...string) int {
		stdout.Reset()
		stderr.Reset()

		return cli.Run(context.Background(), append(arguments, "--client", "grok-build"), root, app, cli.Options{
			Input:       strings.NewReader(input),
			Output:      &stdout,
			ErrorOutput: &stderr,
			Interactive: input != "",
		})
	}

	review := func() string {
		return strings.Join(strings.Fields(stdout.String()), " ")
	}

	if run("", "plan") != 0 || !strings.Contains(review(), "! Deviation: Grok Build cannot restrict this agent's tools") {
		t.Fatalf("plan stopped or did not flag the agent: %s %s", &stdout, &stderr)
	}

	if run("", "apply", "--yes") != 1 || !strings.Contains(stderr.String(), "agent reviewer") || !strings.Contains(stderr.String(), "--deviate") {
		t.Fatalf("--yes alone accepted or did not name the deviation: %s", &stderr)
	}

	if run("no\n", "apply") != 1 || !strings.Contains(stderr.String(), "Accept 1 deviation and apply?") {
		t.Fatalf("interactive apply did not ask about the deviation: %s", &stderr)
	}

	if _, err := os.Stat(filepath.Join(root, ".cursor")); !os.IsNotExist(err) {
		t.Fatal("unaccepted deviation wrote configuration")
	}

	if run("", "apply", "--yes", "--deviate") != 0 {
		t.Fatalf("accepted deviation did not apply: %s", &stderr)
	}

	if _, err := os.Stat(filepath.Join(root, ".cursor/agents/reviewer.md")); err != nil {
		t.Fatal("the agent was not set up without its restriction", err)
	}

	if run("", "apply") != 0 || !strings.Contains(review(), "Accepted deviation: Grok Build cannot restrict") {
		t.Fatalf("accepted deviation asked again or disappeared from review: %s %s", &stdout, &stderr)
	}
}

// Check exits by whether every client can be set up: deviations are named but
// pass, a rejection or an unreadable manifest fails, and no client is saved.
func TestCLICheckReportsEveryClientAndFailsOnRejection(t *testing.T) {
	root, app := workflow(t)
	var stdout, stderr bytes.Buffer
	run := func(arguments ...string) int {
		stdout.Reset()
		stderr.Reset()

		return cli.Run(context.Background(), append([]string{"check"}, arguments...), root, app, cli.Options{
			Output:      &stdout,
			ErrorOutput: &stderr,
		})
	}

	if code := run(); code != 0 || !strings.Contains(stdout.String(), "✓ copilot      no deviations\n") || !strings.Contains(stdout.String(), "! grok-build   1 deviation\n") || !strings.Contains(stdout.String(), "agent reviewer: Grok Build cannot restrict") {
		t.Fatalf("deviating manifest: code=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}

	if code := run("--manifest", "openlune/all-clients.yaml"); code != 0 || strings.Count(stdout.String(), "no deviations\n") != 5 {
		t.Fatalf("clean manifest: code=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}

	rejected := "version: \"0.1\"\nagents:\n  reviewer:\n    description: Review changes.\n    instructions: agents/reviewer.md\n    clients:\n      copilot:\n        nativeTools: [web]\n"
	if err := os.WriteFile(filepath.Join(root, "openlune/rejected.yaml"), []byte(rejected), 0600); err != nil {
		t.Fatal(err)
	}

	if code := run("--manifest", "openlune/rejected.yaml"); code != 1 || !strings.Contains(stdout.String(), "✗ copilot      rejected: ") || !strings.Contains(stdout.String(), "✓ claude-code  no deviations\n") {
		t.Fatalf("rejected manifest: code=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}

	restricted := "version: \"0.1\"\nmcp:\n  remote:\n    transport: http\n    url: https://mcp.example.invalid/mcp\n    tools: [lookup]\n"
	if err := os.WriteFile(filepath.Join(root, "openlune/restricted.yaml"), []byte(restricted), 0600); err != nil {
		t.Fatal(err)
	}

	if code := run("--manifest", "openlune/restricted.yaml"); code != 0 || !strings.Contains(stdout.String(), "! copilot      cannot share a checkout with claude-code: mcp remote\n") {
		t.Fatalf("restricted HTTP manifest: code=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}

	if code := run("--manifest", "openlune/missing.yaml"); code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "openlune/missing.yaml") {
		t.Fatalf("missing manifest: code=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}

	if _, err := os.Stat(filepath.Join(root, ".openlune")); !os.IsNotExist(err) {
		t.Fatal("check saved state in the checkout", err)
	}
}

func TestCLIPortableEffortPlanAndCheck(t *testing.T) {
	root, app := workflow(t)
	manifestPath := filepath.Join(root, "openlune/portable-effort.yaml")
	content := `version: "0.1"
agents:
  reviewer:
    description: Review changes.
    instructions: agents/reviewer.md
    effort: high
    clients:
      claude-code:
        effort: max
      copilot:
        effort: null
`
	if err := os.WriteFile(manifestPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	run := func(args ...string) int {
		stdout.Reset()
		stderr.Reset()
		return cli.Run(context.Background(), append(args, "--manifest", "openlune/portable-effort.yaml"), root, app, cli.Options{Output: &stdout, ErrorOutput: &stderr})
	}
	for clientID, want := range map[string]string{"claude-code": "max", "copilot": "high", "codex": "high", "antigravity": "client default", "grok-build": "client default"} {
		if run("plan", "--client", clientID, "--details") != 0 || !strings.Contains(agentPlanSummary(stdout.String(), "reviewer"), "effort "+want) {
			t.Fatalf("plan for %s: stdout=%q stderr=%q", clientID, &stdout, &stderr)
		}
	}
	code := run("check")
	summary := strings.Join(strings.Fields(stdout.String()), " ")
	if code != 0 || !strings.Contains(summary, "Grok Build needs an explicit model ID to apply portable effort") || !strings.Contains(summary, "Antigravity custom agents have no effort setting") {
		t.Fatalf("check: code=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
}

func TestCLIModelAndEffortWorkflow(t *testing.T) {
	for _, clientID := range []string{"copilot", "claude-code"} {
		for _, test := range []struct {
			name   string
			model  string
			effort string
		}{
			{
				name:  "model only",
				model: "sonnet",
			},
			{
				name:   "effort only",
				effort: "high",
			},
			{
				name:   "both",
				model:  "sonnet",
				effort: "high",
			},
			{
				name:   "explicit inheritance",
				model:  "inherit",
				effort: "medium",
			},
		} {
			if clientID == "copilot" && test.model == "inherit" {
				continue
			}

			if clientID == "copilot" && test.model == "sonnet" {
				test.model = "claude-sonnet-4.6"
			}

			t.Run(clientID+"/"+test.name, func(t *testing.T) {
				otherClient := "copilot"
				if clientID == "copilot" {
					otherClient = "claude-code"
				}
				root, app := workflow(t)
				manifestPath := filepath.Join(root, "openlune/manifest.yaml")
				content, err := os.ReadFile(manifestPath)
				if err != nil {
					t.Fatal(err)
				}

				var overrides strings.Builder
				fmt.Fprintf(&overrides, "\n    clients:\n      %s:\n", clientID)
				expectedModel, expectedEffort := "client default", "client default"

				if test.model != "" {
					fmt.Fprintf(&overrides, "        model: %q\n", test.model)
					expectedModel = test.model
				}

				if test.effort != "" {
					fmt.Fprintf(&overrides, "        effort: %q\n", test.effort)
					expectedEffort = test.effort
				}

				overrides.WriteString("  inherited:\n    description: Use defaults.\n    instructions: agents/reviewer.md\n")
				content = append(content, overrides.String()...)

				if err := os.WriteFile(manifestPath, content, 0600); err != nil {
					t.Fatal(err)
				}

				var stdout, stderr bytes.Buffer
				run := func(args ...string) int {
					stdout.Reset()
					stderr.Reset()

					return cli.Run(context.Background(), append(args, "--details"), root, app, cli.Options{
						Output:      &stdout,
						ErrorOutput: &stderr,
					})
				}

				if run("plan", "--client", otherClient) != 0 || !strings.Contains(agentPlanSummary(stdout.String(), "reviewer"), "model client default effort client default") {
					t.Fatal("another client's settings affected planning", &stderr)
				}

				if run("plan", "--client", clientID) != 0 {
					t.Fatal("settings plan failed", &stderr)
				}

				if !strings.Contains(agentPlanSummary(stdout.String(), "reviewer"), "model "+expectedModel+" effort "+expectedEffort) {
					t.Fatal("plan omitted explicit settings", &stdout)
				}

				if !strings.Contains(agentPlanSummary(stdout.String(), "inherited"), "model client default effort client default") {
					t.Fatal("one agent's settings affected another agent", &stdout)
				}

				if run("apply", "--yes") != 0 || !strings.Contains(agentPlanSummary(stdout.String(), "reviewer"), "model "+expectedModel+" effort "+expectedEffort) {
					t.Fatal("settings apply failed or omitted reviewed settings", &stderr, &stdout)
				}

			})
		}
	}
}

// agentPlanSummary returns one agent's lines up to the next resource.
func agentPlanSummary(output, agentID string) string {
	_, summary, found := strings.Cut(output, " Agent "+agentID+"\n")
	if !found {
		return ""
	}

	summary, _, _ = strings.Cut(summary, "─ ")

	return strings.Join(strings.Fields(strings.ReplaceAll(summary, "│", " ")), " ")
}

func TestCLIRejectsInvalidSettingsBeforeNativeWrites(t *testing.T) {
	for _, clientID := range []string{"copilot", "claude-code"} {
		for field, value := range map[string]string{"model": "bad\x00model", "effort": "bad\x00effort"} {
			t.Run(clientID+"/"+field, func(t *testing.T) {
				outputs := []string{"CLAUDE.md", ".claude/agents/reviewer.md", planning.OwnershipPath}
				if clientID == "copilot" {
					outputs = []string{".github/copilot-instructions.md", ".github/agents/reviewer.agent.md", planning.OwnershipPath}
				}

				root, app := workflow(t)
				manifestPath := filepath.Join(root, "openlune/manifest.yaml")
				content, err := os.ReadFile(manifestPath)
				if err != nil {
					t.Fatal(err)
				}

				content = append(content, fmt.Sprintf("\n    clients:\n      %s:\n        %s: %q\n", clientID, field, value)...)

				if err := os.WriteFile(manifestPath, content, 0600); err != nil {
					t.Fatal(err)
				}

				var stdout, stderr bytes.Buffer

				if cli.Run(context.Background(), []string{"apply", "--client", clientID, "--yes"}, root, app, cli.Options{
					Output:      &stdout,
					ErrorOutput: &stderr,
				}) != 1 || !strings.Contains(stderr.String(), "agent \"reviewer\" "+field) {
					t.Fatal("invalid setting was not rejected with agent/field context", &stderr)
				}

				for _, name := range outputs {
					if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
						t.Fatal("invalid settings published configuration or ownership state", name)
					}
				}
			})
		}
	}
}

func TestCLIPreviewEscapesControlsAndPreservesNativeBytes(t *testing.T) {
	root, app := workflow(t)
	content := []byte("Review café 日本語\rreplacement\x1b[2J\b\t\x7f\u009b\u202e\u2066\u2028\u2029\nLiteral \\r and \\x1b\nlast line")

	if err := os.WriteFile(filepath.Join(root, "openlune/instructions.md"), content, 0600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := cli.Run(context.Background(), []string{"apply", "--client", "claude-code", "--details"}, root, app, cli.Options{
		Input:       strings.NewReader("yes\n"),
		Output:      &stdout,
		ErrorOutput: &stderr,
		Interactive: true,
	})

	if code != 0 {
		t.Fatal("apply failed", &stderr)
	}

	preview := stdout.String()

	for _, raw := range []string{"\r", "\x1b", "\b", "\t", "\x7f", "\u009b", "\u202e", "\u2066", "\u2028", "\u2029"} {
		if strings.Contains(preview, raw) {
			t.Fatalf("preview emitted terminal control %q", raw)
		}
	}

	for _, visible := range []string{"Review café 日本語", `\rreplacement\x1b[2J\b\t\x7f\u009b\u202e\u2066\u2028\u2029`, `Literal \\r and \\x1b`, "+last line\n      \\ No newline at end of file\n"} {
		if !strings.Contains(preview, visible) {
			t.Fatalf("missing visible review content %q in %s", visible, preview)
		}
	}

	if !strings.Contains(stderr.String(), "Apply this setup? [y/N]") {
		t.Fatal("apply did not ask for approval on the diagnostic stream", &stderr)
	}

	actual, err := os.ReadFile(filepath.Join(root, "CLAUDE.md"))
	if err != nil || !bytes.Equal(actual, content) {
		t.Fatalf("native instructions changed during preview escaping: %v", err)
	}
}

func TestWorkflowUsesAdapterDeclaredPaths(t *testing.T) {
	selected := nativeTestAdapter{
		id:   client.ClaudeCode,
		file: ".sample/instructions.txt",
	}
	implementations := []adapter.Adapter{
		selected,
		nativeTestAdapter{
			id:   client.Copilot,
			file: ".second/instructions.txt",
		},
		nativeTestAdapter{
			id:   "test-third",
			file: ".third/instructions.txt",
		},
		nativeTestAdapter{
			id:   "test-fourth",
			file: ".fourth/instructions.txt",
		},
	}
	root, app := workflow(t, implementations...)
	var stdout, stderr bytes.Buffer
	run := func(args ...string) int {
		stdout.Reset()
		stderr.Reset()

		return cli.Run(context.Background(), append(args, "--details"), root, app, cli.Options{
			Output:      &stdout,
			ErrorOutput: &stderr,
		})
	}

	if run("apply", "--manifest", "openlune/instructions-only.yaml", "--client", "claude-code", "--yes") != 0 {
		t.Fatal("custom native workflow failed", &stderr)
	}

	if run("verify", "--manifest", "openlune/instructions-only.yaml") != 0 || run("plan", "--manifest", "openlune/instructions-only.yaml") != 0 || !strings.Contains(stdout.String(), "✓ Up to date.") {
		t.Fatal("custom native workflow did not converge", &stderr, &stdout)
	}

}

// This adapter deliberately uses paths and a file format unrelated to either
// production client. Only the selected ID must exist in the manifest catalog.
type nativeTestAdapter struct {
	id   client.ID
	file string
}

func (implementation nativeTestAdapter) Client() client.ID {
	return implementation.id
}

func (implementation nativeTestAdapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	if setup.Instructions == nil || len(setup.Agents) != 0 {
		return adapter.Compilation{}, fmt.Errorf("test adapter requires project instructions only")
	}

	return adapter.Compilation{
		Client:       implementation.Client(),
		Instructions: map[string]adapter.InstructionsCompilation{"project": {}},
		Files: []artifact.File{
			{
				Resource: spec.Resource{
					Kind: spec.InstructionsKind,
					ID:   "project",
				},
				Path:    implementation.file,
				Content: append([]byte("custom native format\n"), setup.Instructions["project"].Source.Content...),
			},
		},
	}, nil
}

func (implementation nativeTestAdapter) AllowsNativePath(name string) bool {
	return name == implementation.file
}

func requirePOSIXFixture(t *testing.T, reason string) {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip(reason)
	}
}
