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
	"github.com/dominikbraun/openlune/internal/client"
)

func TestSharedInstructionDiscoveryPreservesOwnership(t *testing.T) {
	for _, scenario := range []string{"unchanged", "unmanaged", "unmanaged-matching", "edited", "missing", "other-path", "other-client"} {
		t.Run(scenario, func(t *testing.T) {
			root, app := workflow(t,
				nativeTestAdapter{
					id:      client.ClaudeCode,
					file:    "AGENTS.md",
					aliases: []string{"SHARED.md"},
				},
				nativeTestAdapter{
					id:      client.CopilotCLI,
					file:    "AGENTS.md",
					aliases: []string{"SHARED.md", "OTHER.md"},
				},
			)
			var stdout, stderr bytes.Buffer
			run := func(command string, extra ...string) int {
				stdout.Reset()
				stderr.Reset()
				args := append([]string{command, "--manifest", "openlune/instructions-only.yaml"}, extra...)

				return cli.Run(context.Background(), append(args, "--details"), root, app, cli.Options{
					Output:      &stdout,
					ErrorOutput: &stderr,
				})
			}
			write := func(name, content string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}

			// A discovery alias shared with the selected adapter is not evidence
			// that a different client owns configuration in this checkout.
			write("SHARED.md", "Shared instruction alias.\n")

			if scenario == "unmanaged" || scenario == "unmanaged-matching" {
				content := "Unmanaged instructions.\n"
				if scenario == "unmanaged-matching" {
					source, err := os.ReadFile(filepath.Join(root, "openlune/instructions.md"))
					if err != nil {
						t.Fatal(err)
					}

					content = "custom native format\n" + string(source)
				}

				write("AGENTS.md", content)
				if run("apply", "--client", "claude-code", "--yes") != 1 || !strings.Contains(stderr.String(), "unmanaged collision") {
					t.Fatal("shared path bypassed unmanaged collision", &stderr)
				}

				return
			}

			if run("apply", "--client", "claude-code", "--yes") != 0 {
				t.Fatal("initial shared-path apply failed", &stderr)
			}

			switch scenario {
			case "unchanged":
				before := snapshot(t, root)
				if run("verify") != 0 || run("plan") != 0 || !strings.Contains(stdout.String(), "No configuration changes.") || run("apply", "--yes") != 0 || !strings.Contains(stdout.String(), "Applied 0 configuration change(s).") {
					t.Fatal("shared-path workflow did not converge", &stdout, &stderr)
				}

				if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
					t.Fatal("unchanged shared-path workflow changed files")
				}

				return
			case "edited":
				write("AGENTS.md", "Locally edited.\n")
			case "missing":
				if err := os.Remove(filepath.Join(root, "AGENTS.md")); err != nil {
					t.Fatal(err)
				}
			case "other-path":
				write("OTHER.md", "Other client only.\n")
				for _, command := range []string{"plan", "apply", "verify"} {
					extra := []string{}
					if command == "apply" {
						extra = append(extra, "--yes")
					}

					if run(command, extra...) != 0 {
						t.Fatalf("%s rejected unrelated instructions: %s", command, &stderr)
					}

					if command != "verify" && !strings.Contains(stdout.String(), "Instructions at OTHER.md") {
						t.Fatal("review omitted other-client discovery", &stdout)
					}
				}

				if content, err := os.ReadFile(filepath.Join(root, "OTHER.md")); err != nil || string(content) != "Other client only.\n" {
					t.Fatal("unrelated instructions changed", err)
				}

				return
			case "other-client":
				if run("apply", "--client", "copilot-cli", "--yes") != 0 {
					t.Fatal("shared path could not record the second client", &stderr)
				}

				for _, id := range []string{"copilot-cli", "claude-code"} {
					if run("verify", "--client", id) != 0 || run("apply", "--client", id, "--yes") != 0 {
						t.Fatal("shared client did not converge", &stderr)
					}
				}

				return
			}

			want := "missing or locally modified"
			for _, command := range []string{"plan", "verify", "apply"} {
				extra := []string{}
				if command == "apply" {
					extra = append(extra, "--yes")
				}

				if run(command, extra...) != 1 || !strings.Contains(stderr.String(), want) {
					t.Fatalf("%s did not preserve conflict checks: %s", command, &stderr)
				}
			}
		})
	}
}
