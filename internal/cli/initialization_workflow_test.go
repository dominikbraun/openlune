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

func TestCLIInitializationReviewAndExplicitDecisions(t *testing.T) {
	requirePOSIXFixture(t, "fixture executes /bin/sh and /bin/cat")

	root, app := workflow(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	app.Planner.Executable = executable
	app.Applier.Planner = app.Planner
	app.Verifier.Planner = app.Planner
	manifest := `version: "0.1"
mcp:
  index:
    command: /bin/cat
    transport: stdio
    initialize:
      command: /bin/sh
      args: [-c, 'printf "ran\n" >> initialized; test "$MODE" != fail']
      env: {MODE: fail}
`
	manifestPath := filepath.Join(root, "openlune/manifest.yaml")
	if err := os.WriteFile(manifestPath, []byte(manifest), 0600); err != nil {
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

	if run("plan", "--client", "copilot", "--plain") != 0 {
		t.Fatal(stderr.String())
	}

	for _, disclosure := range []string{"Initialize", "fresh", "Init command", "Init args", "Init env", "EOF input", "effects remain", "Inherited environment changes alone do not require rerun", "all effective values are rechecked"} {
		if !strings.Contains(strings.Join(strings.Fields(stdout.String()), " "), disclosure) {
			t.Fatalf("plan omitted %q: %s", disclosure, &stdout)
		}
	}

	before := snapshot(t, root)
	if run("verify") != 1 || !strings.Contains(stdout.String(), "initialization: fresh") {
		t.Fatal("fresh initialization was not reported by verify", &stdout, &stderr)
	}

	if !equalSnapshots(before, snapshot(t, root)) {
		t.Fatal("verify initialized or wrote files")
	}

	if run("apply", "--yes") != 1 || !strings.Contains(stderr.String(), "--retry-init index") {
		t.Fatal("failed initializer did not stop apply", &stdout, &stderr)
	}

	if run("apply", "--yes") != 1 || !strings.Contains(stderr.String(), "retry required") {
		t.Fatal("--yes implicitly retried initialization", &stdout, &stderr)
	}

	manifest = strings.Replace(manifest, "MODE: fail", "MODE: success", 1)
	if err := os.WriteFile(manifestPath, []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}

	if run("apply", "--yes", "--retry-init", "index") != 0 || !strings.Contains(stdout.String(), "Initialized 1 MCP server(s)") || !strings.Contains(stdout.String(), "Init decision") {
		t.Fatal("explicit retry did not execute or show its decision", &stdout, &stderr)
	}

	if run("apply", "--yes") != 0 || !strings.Contains(stdout.String(), "reused 1 successful initialization(s)") {
		t.Fatal("repeat CLI apply did not reuse success", &stdout, &stderr)
	}

	if run("apply", "--yes", "--rerun-init", "index") != 0 || !strings.Contains(stdout.String(), "Initialized 1 MCP server(s)") {
		t.Fatal("forced rerun failed", &stdout, &stderr)
	}

	if run("verify") != 0 {
		t.Fatal("verify did not converge", &stdout, &stderr)
	}

	for _, args := range [][]string{
		{"apply", "--yes", "--retry-init", "../index"},
		{"apply", "--yes", "--retry-init", "index", "--retry-init", "index"},
		{"apply", "--yes", "--retry-init", "index", "--rerun-init", "index"},
		{"plan", "--retry-init", "index"},
		{"verify", "--rerun-init", "index"},
	} {
		if run(args...) != 2 {
			t.Fatalf("accepted invalid initialization options %v: %s", args, &stderr)
		}
	}

	if run("apply", "--yes", "--rerun-init", "absent") != 1 {
		t.Fatal("accepted a decision for an undeclared initializer")
	}
}

func TestCLIInitializerOutputVisibility(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("requires POSIX shell")
	}
	for _, details := range []bool{false, true} {
		for _, fail := range []bool{false, true} {
			t.Run(fmt.Sprintf("details=%v/fail=%v", details, fail), func(t *testing.T) {
				root, app := workflow(t)
				executable, err := os.Executable()
				if err != nil {
					t.Fatal(err)
				}
				app.Planner.Executable = executable
				app.Applier.Planner = app.Planner
				exit := "0"
				if fail {
					exit = "1"
				}
				script := "printf 'stdout-sentinel\\033[2J\\n'\nprintf 'stderr-sentinel\\n' >&2\nexit " + exit + "\n"
				if err := os.WriteFile(filepath.Join(root, "initialize.sh"), []byte(script), 0600); err != nil {
					t.Fatal(err)
				}
				manifest := `version: "0.1"
mcp:
  my_server:
    transport: stdio
    command: /bin/cat
    initialize:
      command: /bin/sh
      args: [initialize.sh]
`
				if err := os.WriteFile(filepath.Join(root, "openlune/manifest.yaml"), []byte(manifest), 0600); err != nil {
					t.Fatal(err)
				}
				var stdout, stderr bytes.Buffer
				args := []string{"apply", "--client", "copilot", "--yes", "--plain"}
				if details {
					args = append(args, "--details")
				}
				code := cli.Run(t.Context(), args, root, app, cli.Options{
					Output:      &stdout,
					ErrorOutput: &stderr,
				})
				if (code != 0) != fail {
					t.Fatalf("exit=%d: %s", code, &stderr)
				}
				logs := stderr.String()
				for _, sentinel := range []string{"stdout-sentinel", "stderr-sentinel"} {
					if strings.Contains(logs, sentinel) != (details || fail) {
						t.Fatalf("%s visibility: %q", sentinel, logs)
					}
				}
				if strings.Contains(logs, "\x1b") {
					t.Fatalf("unescaped output: %q", logs)
				}
			})
		}
	}
}
