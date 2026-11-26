package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/cli"
	"github.com/dominikbraun/openlune/internal/credentialstore"
)

func TestEnvironmentOverviewAndDetails(t *testing.T) {
	requirePOSIXFixture(t, "fixture requires /bin/cat")

	for _, clientID := range []string{"copilot", "claude-code"} {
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
  project:
    source: instructions.md
agents:
  reviewer:
    name: code-review
    description: Reviews café changes.
    instructions: agents/reviewer.md
    capabilities: [files.read, files.write]
    clients:
      copilot:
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

			for _, want := range []string{"+ Instructions", "+ Agent code-review (reviewer)", "Reviews café changes.", "tools read files, write files", "+ MCP server first-native (first)", "+ MCP server second", "command /bin/cat", "4 to add"} {
				if !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), want) {
					t.Fatalf("missing %q: %s", want, &stdout)
				}
			}

			nativeLabel := "native tools  web"
			otherNative := "WebFetch"
			if clientID == "claude-code" {
				nativeLabel = "native tools  WebFetch"
				otherNative = "native tools  web"
			}

			if !strings.Contains(stdout.String(), nativeLabel) || strings.Contains(stdout.String(), otherNative) {
				t.Fatal("overview lost selected-client native additions", &stdout)
			}

			for _, hidden := range []string{"sha256", "mcpServers", "ownership.json", "allowlist", "model", "effort", "status", "Use --details"} {
				if strings.Contains(stdout.String(), hidden) {
					t.Fatalf("technical detail %q leaked: %s", hidden, &stdout)
				}
			}

			if run("verify") != 1 || !strings.Contains(stdout.String(), "not applied yet") || strings.Count(stdout.String(), "✗ MCP server") != 2 {
				t.Fatal("verify omitted configuration findings", &stdout, &stderr)
			}

			if run("apply", "--yes") != 0 || !strings.Contains(stdout.String(), "✓ Setup applied for") {
				t.Fatal(&stdout, &stderr)
			}

			// The resource list carries the changes; one blank line leads into the
			// checklist that ends with the result.
			if strings.Contains(stdout.String(), "to add") || !strings.Contains(stdout.String(), "/bin/cat\n\n  ✓ Setup applied for") {
				t.Fatal("apply did not close the resource list with its checklist", &stdout)
			}

			if !strings.Contains(stdout.String(), "server connections") {
				t.Fatal("stdio apply omitted the client handoff", &stdout)
			}

			if run("verify") != 0 || !strings.Contains(stdout.String(), "✓ Setup matches the manifest.") || strings.Count(stdout.String(), "✓ MCP server") != 2 {
				t.Fatal(&stdout, &stderr)
			}

			before := snapshot(t, root)

			if run("apply") != 0 || !strings.Contains(stdout.String(), "✓ Up to date.") || strings.Contains(stdout.String(), "/bin/cat") || !equalSnapshots(before, snapshot(t, root)) {
				t.Fatal("repeat apply did not converge quietly without writes or approval", &stdout, &stderr)
			}

			// Changing a launch binding must update only that server, even though both
			// native entries and saved launch settings share documents.
			manifest = strings.Replace(manifest, "name: first-native", "name: renamed-native", 1)
			manifest = strings.Replace(manifest, "command: /bin/cat", "command: /bin/cat\n    args: [changed]", 1)
			writeManifest()

			if run("plan") != 0 {
				t.Fatal(&stderr)
			}

			for _, want := range []string{"+ MCP server renamed-native (first)", "command /bin/cat changed", "· MCP server second", "remove first-native in .mcp.json"} {
				if !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), want) {
					t.Fatalf("missing %q: %s", want, &stdout)
				}
			}

			if run("apply", "--yes") != 0 {
				t.Fatal(&stderr)
			}

			manifest = strings.Replace(manifest, "args: [changed]", "args: [another]", 1)
			writeManifest()

			if run("plan") != 0 || !strings.Contains(stdout.String(), "~ MCP server renamed-native (first)") || !strings.Contains(stdout.String(), "/bin/cat another") || !strings.Contains(stdout.String(), "· MCP server second") {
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

			for _, want := range []string{"native tools " + nativeAddition, "allowlist", "grants " + nativeWrite + " for files.write", "~ .openlune/mcp.json", `+ "another"`, "Agent code-review (reviewer)", "model client default", "all advertised"} {
				if !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), want) {
					t.Fatalf("details omitted %q: %s", want, &stdout)
				}
			}
		})
	}
}

func TestHTTPMCPClientHandoff(t *testing.T) {
	for _, clientID := range []string{"copilot", "claude-code"} {
		for _, details := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/details=%t", clientID, details), func(t *testing.T) {
				root, app := workflow(t)
				manifest := "version: '0.1'\nmcp:\n  atlassian:\n    transport: http\n    url: https://mcp.atlassian.com/v2/mcp\n"
				if err := os.WriteFile(filepath.Join(root, "openlune/manifest.yaml"), []byte(manifest), 0600); err != nil {
					t.Fatal(err)
				}

				for index, command := range []string{"plan", "apply", "verify", "apply"} {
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
					next := "Check the MCP server connections in GitHub Copilot."
					if clientID == "claude-code" {
						next = "Run /mcp in Claude Code"
					}

					// Review names the endpoint while it is new; the handoff
					// follows only an apply that set something up.
					pending := index < 2

					if strings.Contains(output, "https://mcp.atlassian.com/v2/mcp") != (pending || details) {
						t.Fatalf("%s showed the endpoint at the wrong time: %s", command, output)
					}

					if strings.Contains(output, next) != (index == 1) {
						t.Fatalf("%s misplaced the client handoff %q: %s", command, next, output)
					}

					if command == "verify" && !strings.Contains(output, "✓ Setup matches the manifest.") {
						t.Fatalf("verify did not confirm the configuration: %s", output)
					}
				}
			})
		}
	}
}

func TestMCPEnvironmentSourceReviewDoesNotResolveCredentials(t *testing.T) {
	requirePOSIXFixture(t, "fixture requires /bin/cat")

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
		args := []string{"plan", "--client", "copilot", "--plain"}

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
	app.Verifier.Secrets = store

	for _, command := range []string{"apply", "verify"} {
		var output, errorOutput bytes.Buffer
		args := []string{command, "--client", "copilot", "--plain"}
		if command == "apply" {
			args = append(args, "--yes")
		}

		if code := cli.Run(context.Background(), args, root, app, cli.Options{
			Output:      &output,
			ErrorOutput: &errorOutput,
			Secrets:     store,
		}); code != 0 || strings.Contains(output.String()+errorOutput.String(), secret) || strings.Contains(output.String(), "secret set") {
			t.Fatalf("%s exposed or reported a stored credential: exit=%d / %q / %q", command, code, &output, &errorOutput)
		}
	}

	// Presence decides the report: a target only a stored credential can set
	// fails verify, an env: alternative or an unanswering store does not.
	for _, test := range []struct {
		name    string
		store   *secretStore
		verify  int
		outcome string
	}{
		{
			name:    "missing",
			store:   &secretStore{},
			verify:  1,
			outcome: `"OS_TOKEN": secret "github-token" is not stored; run openlune secret set "github-token"`,
		},
		{
			name: "store unavailable",
			store: &secretStore{
				values: map[string]string{"github-token": secret},
				err:    errors.New(secret),
			},
			outcome: `"OS_TOKEN": could not check secret "github-token": ` + credentialstore.ErrUnavailable.Error(),
		},
	} {
		app.Verifier.Secrets = test.store

		for _, command := range []string{"apply", "verify"} {
			var output, errorOutput bytes.Buffer
			want := 0
			if command == "verify" {
				want = test.verify
			}

			// Details name files; no file holds or fixes a stored credential.
			args := []string{command, "--client", "copilot", "--plain", "--details"}
			if command == "apply" {
				args = append(args, "--yes")
			}

			code := cli.Run(context.Background(), args, root, app, cli.Options{
				Output:         &output,
				ErrorOutput:    &errorOutput,
				OutputTerminal: cli.Terminal{Width: 400},
				Secrets:        test.store,
			})
			// The client's environment may set this target, so an unchanged
			// apply does not repeat it; verify, the explicit check, does.
			alternative := strings.Contains(output.String(), `"GITHUB_PERSONAL_ACCESS_TOKEN"`)

			if code != want || !strings.Contains(output.String(), test.outcome) || alternative != (command == "verify") || strings.Contains(output.String(), `mcp.json: target`) || strings.Contains(output.String()+errorOutput.String(), secret) {
				t.Fatalf("%s with %s credential: exit=%d / %q / %q", command, test.name, code, &output, &errorOutput)
			}

			if command == "verify" && strings.Contains(output.String(), "openlune apply") {
				t.Fatalf("verify sent a credential problem to apply: %q", &output)
			}
		}
	}

	// An apply that changes the server names the env: alternative once.
	manifest = strings.Replace(manifest, "OS_TOKEN", "STORED_TOKEN", 1)
	if err := os.WriteFile(filepath.Join(root, "openlune/manifest.yaml"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}

	var output, errorOutput bytes.Buffer

	if code := cli.Run(context.Background(), []string{"apply", "--client", "copilot", "--plain", "--yes"}, root, app, cli.Options{
		Output:         &output,
		ErrorOutput:    &errorOutput,
		OutputTerminal: cli.Terminal{Width: 400},
		Secrets:        &secretStore{},
	}); code != 0 || !strings.Contains(output.String(), `the client's environment sets "OPENLUNE_REVIEW_TOKEN" or "LAST_REVIEW_TOKEN"`) || !strings.Contains(output.String(), `"STORED_TOKEN": secret "github-token" is not stored`) {
		t.Fatalf("changed apply: exit=%d / %q / %q", code, &output, &errorOutput)
	}
}

func TestCopilotEmptyToolsReview(t *testing.T) {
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

	for _, empty := range []bool{false, true} {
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

		run("plan", "--client", "copilot")
		preview := strings.Join(strings.Fields(stdout.String()), " ")
		if empty && strings.Count(preview, "tools none") != 2 {
			t.Fatalf("plan lost empty tool selections: %s", &stdout)
		}

	}
}
