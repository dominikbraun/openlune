package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/cli"
)

func TestEnvironmentOverviewAndDetails(t *testing.T) {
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
			manifest := `version: "0.1"
instructions:
  source: instructions.md
agents:
  reviewer:
    name: code-review
    description: Reviews café changes.
    instructions: agents/reviewer.md
    capabilities: [files.read, files.write]
    clients:
      copilot-cli:
        nativeTools: [web]
      claude-code:
        nativeTools: [WebFetch]
mcp:
  first:
    name: first-native
    transport: stdio
    command: /bin/cat
  second:
    transport: stdio
    command: /bin/cat
`
			manifestPath := filepath.Join(root, "openlune/manifest.yaml")
			writeManifest := func() {
				t.Helper()
				if err := os.WriteFile(manifestPath, []byte(manifest), 0600); err != nil {
					t.Fatal(err)
				}
			}

			writeManifest()
			var stdout, stderr bytes.Buffer
			run := func(args ...string) int {
				t.Helper()
				stdout.Reset()
				stderr.Reset()

				code := cli.Run(context.Background(), args, root, app, cli.Options{
					Output:      &stdout,
					ErrorOutput: &stderr,
				})

				for _, noise := range []string{"Configuration checked offline", "Use --details"} {
					if strings.Contains(stdout.String(), noise) {
						t.Fatalf("routine footer %q in %v: %s", noise, args, &stdout)
					}
				}

				return code
			}

			if run("plan", "--client", clientID, "--plain") != 0 {
				t.Fatal(&stderr)
			}

			for _, want := range []string{"Project instructions · add", "Agent code-review (reviewer) · add", "Reviews café changes.", "Tool access: read files, create and modify files", "MCP server first-native (first) · add", "MCP server second · add", "external prerequisite checked"} {
				if !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), want) {
					t.Fatalf("missing %q: %s", want, &stdout)
				}
			}

			nativeLabel := "Native additions: web"
			otherNative := "WebFetch"
			if clientID == "claude-code" {
				nativeLabel = "Native additions: WebFetch"
				otherNative = "Native additions: web"
			}

			if !strings.Contains(stdout.String(), nativeLabel) || strings.Contains(stdout.String(), otherNative) {
				t.Fatal("overview lost selected-client native additions", &stdout)
			}

			for _, hidden := range []string{"sha256", "mcpServers", "ownership.json", "+++", "Adapter", "Model:", "Effort:", "separate from agent access", "Configuration checked offline", "Use --details"} {
				if strings.Contains(stdout.String(), hidden) {
					t.Fatalf("technical detail %q leaked: %s", hidden, &stdout)
				}
			}

			if run("verify") != 1 || !strings.Contains(stdout.String(), "not been applied") {
				t.Fatal("verify omitted configuration findings", &stdout, &stderr)
			}

			if run("apply", "--yes") != 0 || !strings.Contains(stdout.String(), "environment configuration applied") {
				t.Fatal(&stdout, &stderr)
			}

			if !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), "OpenLune has not started MCP servers") {
				t.Fatal("stdio apply omitted the client handoff", &stdout)
			}

			if run("verify") != 0 || !strings.Contains(stdout.String(), "matches declared inputs") {
				t.Fatal(&stdout, &stderr)
			}

			before := snapshot(t, root)

			if run("apply", "--yes") != 0 || !strings.Contains(stdout.String(), "environment configuration is unchanged") || !equalSnapshots(before, snapshot(t, root)) {
				t.Fatal("repeat apply did not converge without writes", &stdout, &stderr)
			}

			// Changing a launch binding must update only that server, even though both
			// native entries and saved launch settings share documents.
			manifest = strings.Replace(manifest, "name: first-native", "name: renamed-native", 1)
			manifest = strings.Replace(manifest, "command: /bin/cat", "command: /bin/cat\n    args: [changed]", 1)
			writeManifest()

			if run("plan") != 0 {
				t.Fatal(&stderr)
			}

			for _, want := range []string{"MCP server renamed-native (first) · add", "MCP server second · unchanged", "Retained mcp first at .mcp.json"} {
				if !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), want) {
					t.Fatalf("missing %q: %s", want, &stdout)
				}
			}

			if run("apply", "--yes") != 0 {
				t.Fatal(&stderr)
			}

			manifest = strings.Replace(manifest, "args: [changed]", "args: [another]", 1)
			writeManifest()

			if run("plan") != 0 || !strings.Contains(stdout.String(), "MCP server renamed-native (first) · update") || !strings.Contains(stdout.String(), "MCP server second · unchanged") {
				t.Fatal("launch-only change mislabeled resources", &stdout, &stderr)
			}

			if run("plan", "--details", "--plain") != 0 {
				t.Fatal(&stderr)
			}

			nativeWrite := "edit"
			nativeAddition := "web"
			if clientID == "claude-code" {
				nativeWrite = "NotebookEdit"
				nativeAddition = "WebFetch"
			}

			for _, want := range []string{"Added tools [" + nativeAddition + "]", "Final tools", "Explicit native tool requests", nativeWrite, "Editing can reveal existing content", "---", "+++", ".openlune/mcp.json", "Agent reviewer", "Native tool", "Adapter", "inherited", "separate from server exposure"} {
				if !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), want) {
					t.Fatalf("details omitted %q: %s", want, &stdout)
				}
			}
		})
	}
}

func TestHTTPMCPClientHandoff(t *testing.T) {
	for _, clientID := range []string{"copilot-cli", "claude-code"} {
		for _, details := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/details=%t", clientID, details), func(t *testing.T) {
				root, app := workflow(t)
				manifest := "version: '0.1'\nmcp:\n  atlassian:\n    transport: http\n    url: https://mcp.atlassian.com/v2/mcp\n"
				if err := os.WriteFile(filepath.Join(root, "openlune/manifest.yaml"), []byte(manifest), 0600); err != nil {
					t.Fatal(err)
				}

				for _, command := range []string{"plan", "apply", "verify", "apply"} {
					var stdout, stderr bytes.Buffer
					args := []string{command, "--client", clientID, "--plain"}
					if command == "apply" {
						args = append(args, "--yes")
					}

					if details {
						args = append(args, "--details")
					}

					code := cli.Run(context.Background(), args, root, app, cli.Options{
						Output:      &stdout,
						ErrorOutput: &stderr,
					})
					if code != 0 {
						t.Fatalf("%s failed: %s %s", command, &stdout, &stderr)
					}

					output := strings.Join(strings.Fields(stdout.String()), " ")
					for _, want := range []string{"https://mcp.atlassian.com/v2/mcp", "authentication"} {
						if !strings.Contains(output, want) {
							t.Fatalf("%s omitted %q: %s", command, want, output)
						}
					}

					if command == "apply" {
						name := "Copilot CLI"
						if clientID == "claude-code" {
							name = "Claude Code"
						}

						for _, want := range []string{"OpenLune has not started MCP servers", "Use /mcp in " + name, "project trust and sign-in"} {
							if !strings.Contains(output, want) {
								t.Fatalf("apply omitted handoff %q: %s", want, output)
							}
						}
					}

					if command == "verify" && !strings.Contains(output, "Apply writes configuration; the AI client starts local servers, connects to HTTP servers and handles authentication.") {
						t.Fatalf("verify implied a live HTTP check: %s", output)
					}
				}
			})
		}
	}
}

func TestMCPEnvironmentSourceReviewDoesNotResolveCredentials(t *testing.T) {
	root, app := workflow(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	app.Planner.Executable = executable
	app.Applier.Planner = app.Planner
	app.Verifier.Planner = app.Planner

	const secret = "plan-credential-sentinel"
	t.Setenv("OPENLUNE_REVIEW_TOKEN", secret)
	manifest := `version: "0.1"
mcp:
  github:
    transport: stdio
    command: /bin/cat
    envFrom:
      GITHUB_PERSONAL_ACCESS_TOKEN: ["env:OPENLUNE_REVIEW_TOKEN", "secret:github-token", "env:LAST_REVIEW_TOKEN"]
      OS_TOKEN: "secret:github-token"
`
	if err := os.WriteFile(filepath.Join(root, "openlune/manifest.yaml"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}

	for _, details := range []bool{false, true} {
		store := &secretStore{values: map[string]string{"github-token": secret}}
		var output, errorOutput bytes.Buffer
		args := []string{"plan", "--client", "copilot-cli", "--plain"}

		if details {
			args = append(args, "--details")
		}

		code := cli.Run(context.Background(), args, root, app, cli.Options{
			Output:      &output,
			ErrorOutput: &errorOutput,
			Secrets:     store,
		})
		if code != 0 {
			t.Fatal(&errorOutput)
		}

		if store.calls != 0 || !strings.Contains(output.String(), "secret:github-token") || !strings.Contains(output.String(), "GITHUB_PERSONAL_ACCESS_TOKEN") || !strings.Contains(strings.Join(strings.Fields(output.String()), ""), "env:OPENLUNE_REVIEW_TOKEN→secret:github-token→env:LAST_REVIEW_TOKEN") || strings.Contains(output.String()+errorOutput.String(), secret) {
			t.Fatalf("credential reference review changed/leaked: %q / %q", &output, &errorOutput)
		}
	}

	store := &secretStore{values: map[string]string{"github-token": secret}}
	for _, command := range []string{"apply", "verify"} {
		var output, errorOutput bytes.Buffer
		args := []string{command, "--client", "copilot-cli", "--plain"}
		if command == "apply" {
			args = append(args, "--yes")
		}

		if code := cli.Run(context.Background(), args, root, app, cli.Options{
			Output:      &output,
			ErrorOutput: &errorOutput,
			Secrets:     store,
		}); code != 0 || store.calls != 0 || strings.Contains(output.String()+errorOutput.String(), secret) {
			t.Fatalf("%s read or exposed a credential: exit=%d / %q / %q", command, code, &output, &errorOutput)
		}
	}
}
