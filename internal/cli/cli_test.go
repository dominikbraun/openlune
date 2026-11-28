package cli_test

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/cli"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/openlune"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/releasecheck"
	"github.com/dominikbraun/openlune/internal/verification"
)

// Exercise argument parsing through OpenLune to an injected command service,
// including errors: the CLI must not turn failed work into successful output.
func TestCommandRouting(t *testing.T) {
	for _, command := range []string{"plan", "apply", "verify"} {
		t.Run(command, func(t *testing.T) {
			services := &recordingServices{err: errors.New("service rejected inputs")}
			ctx := context.Background()
			root := t.TempDir()
			var stdout, stderr bytes.Buffer

			if err := os.Mkdir(filepath.Join(root, "config"), 0700); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(filepath.Join(root, "config/custom.yaml"), nil, 0600); err != nil {
				t.Fatal(err)
			}

			code := cli.Run(ctx, []string{command, "--manifest", "config/custom.yaml", "--client", "claude-code"}, root, services, cli.Options{
				Output:      &stdout,
				ErrorOutput: &stderr,
			})

			if code != 1 || !strings.Contains(stderr.String(), services.err.Error()) || stdout.Len() != 0 {
				t.Fatalf("failed service: code=%d stdout=%q stderr=%q", code, &stdout, &stderr)
			}

			want := call{command, root, "config/custom.yaml", client.ClaudeCode, ctx}

			if !reflect.DeepEqual(services.calls, []call{want}) {
				t.Fatalf("calls = %#v, want %#v", services.calls, want)
			}
		})
	}
}

func TestHelpAndInvalidArgumentsDoNotInvokeServices(t *testing.T) {
	for _, test := range []struct {
		args []string
		code int
	}{
		{nil, 0},
		{[]string{"--help"}, 0},
		{[]string{"plan", "--help"}, 0},
		{[]string{"unknown"}, 2},
		{[]string{"apply", "--out", "plan.json"}, 2},
		{[]string{"plan", "--out", "review.json"}, 2},
		{[]string{"apply", "--plan", "review.json"}, 2},
		{[]string{"apply", "--recover", "--yes"}, 2},
		{[]string{"verify", "extra"}, 2},
		{[]string{"version", "extra"}, 2},
		{[]string{"check", "extra"}, 2},
		{[]string{"check", "--client", "cursor"}, 2},
		{[]string{"plan", "--color", "rainbow"}, 2},
		{[]string{"plan", "--directory"}, 2},
		{[]string{"apply", "-C"}, 2},
	} {
		t.Run(strings.Join(test.args, " "), func(t *testing.T) {
			services := &recordingServices{}
			var stdout, stderr bytes.Buffer

			code := cli.Run(context.Background(), test.args, t.TempDir(), services, cli.Options{
				Output:      &stdout,
				ErrorOutput: &stderr,
			})

			if code != test.code || len(services.calls) != 0 {
				t.Fatalf("code=%d calls=%v stdout=%q stderr=%q", code, services.calls, &stdout, &stderr)
			}
		})
	}
}

func TestVersionPrintsTheSuppliedBuildVersion(t *testing.T) {
	services := &recordingServices{}
	var stdout, stderr bytes.Buffer

	code := cli.Run(context.Background(), []string{"version"}, t.TempDir(), services, cli.Options{
		Output:      &stdout,
		ErrorOutput: &stderr,
		Version:     "v1.2.3",
	})

	if code != 0 || stdout.String() != "v1.2.3\n" || stderr.Len() != 0 || len(services.calls) != 0 {
		t.Fatalf("code=%d calls=%v stdout=%q stderr=%q", code, services.calls, &stdout, &stderr)
	}
}

// Verification without a service must fail without saving a choice or changing
// repository configuration or the fake home.
func TestUnwiredServicesFailWithoutNativeWrites(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()

	t.Setenv("HOME", home)

	for _, dir := range []string{root, home} {
		if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("user-owned instructions\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	beforeRoot, beforeHome := snapshot(t, root), snapshot(t, home)
	app := &openlune.OpenLune{}

	for _, command := range []string{"verify"} {
		var stdout, stderr bytes.Buffer

		code := cli.Run(context.Background(), []string{command, "--client", "copilot"}, root, app, cli.Options{
			Output:      &stdout,
			ErrorOutput: &stderr,
		})

		if code != 1 || !strings.Contains(stderr.String(), "planner requires") || stdout.Len() != 0 {
			t.Fatalf("%s: code=%d stdout=%q stderr=%q", command, code, &stdout, &stderr)
		}
	}

	if !reflect.DeepEqual(beforeRoot, snapshot(t, root)) || !reflect.DeepEqual(beforeHome, snapshot(t, home)) {
		t.Fatal("foundation commands mutated repository or home configuration")
	}
}

func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()

	files := make(map[string]string)

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		if entry.IsDir() {
			files[rel+"/"] = ""

			return nil
		}

		content, err := os.ReadFile(path)
		files[rel] = string(content)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

type call struct {
	command, repositoryRoot, manifestPath string
	client                                client.ID
	ctx                                   context.Context
}

type recordingServices struct {
	calls    []call
	err      error
	verified verification.Result
}

func (s *recordingServices) Plan(ctx context.Context, req planning.Request) (planning.Result, error) {
	s.calls = append(s.calls, call{"plan", req.RepositoryRoot, req.ManifestPath, req.Client, ctx})

	return planning.Result{}, s.err
}

func (s *recordingServices) Apply(ctx context.Context, req application.Request) (application.Result, error) {
	s.calls = append(s.calls, call{"apply", req.RepositoryRoot, req.ManifestPath, req.Client, ctx})

	return application.Result{}, s.err
}

func (s *recordingServices) Verify(ctx context.Context, req verification.Request) (verification.Result, error) {
	s.calls = append(s.calls, call{"verify", req.RepositoryRoot, req.ManifestPath, req.Client, ctx})

	return s.verified, s.err
}

// The closing advice follows the findings: apply resolves everything except a
// credential that is not stored and a command a client starts that is missing.
func TestVerifyAdviceFollowsTheFindings(t *testing.T) {
	pending := verification.Finding{Message: "initializer is not prepared yet"}
	credential := verification.Finding{
		Message: "secret is not stored",
		Remedy:  verification.StoreCredential,
	}
	command := verification.Finding{
		Message: `command "tracker-mcp" was not found in its effective PATH`,
		Remedy:  verification.InstallCommand,
	}

	for _, test := range []struct {
		name       string
		findings   []verification.Finding
		apply      bool
		credential bool
		command    bool
	}{
		{
			name:     "pending work",
			findings: []verification.Finding{pending},
			apply:    true,
		},
		{
			name:     "pending work, credential and command",
			findings: []verification.Finding{credential, command, pending},
			apply:    true,
		},
		{
			name:       "credential only",
			findings:   []verification.Finding{credential},
			credential: true,
		},
		{
			name:     "command only",
			findings: []verification.Finding{command},
			command:  true,
		},
		{
			name:       "credential and command",
			findings:   []verification.Finding{command, credential},
			credential: true,
			command:    true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output, errorOutput bytes.Buffer
			services := &recordingServices{verified: verification.Result{Findings: test.findings}}

			code := cli.Run(context.Background(), []string{"verify", "--client", "copilot", "--plain"}, t.TempDir(), services, cli.Options{
				Output:      &output,
				ErrorOutput: &errorOutput,
			})
			if code != 1 || strings.Contains(output.String(), "Run openlune apply") != test.apply || strings.Contains(output.String(), "openlune secret set") != test.credential || strings.Contains(output.String(), "Install them where the clients that start the servers find them") != test.command {
				t.Fatalf("exit=%d / %q / %q", code, &output, &errorOutput)
			}
		})
	}
}

func (s *recordingServices) Check(ctx context.Context, req planning.CheckRequest) (planning.CheckResult, error) {
	s.calls = append(s.calls, call{"check", req.RepositoryRoot, req.ManifestPath, "", ctx})

	return planning.CheckResult{}, s.err
}

// Successful interactive configuration commands report a newer release after
// their own output; failures, redirected diagnostics and MCP launches do not.
// A fresh record supplies the release, so no case contacts an endpoint.
func TestReleaseNoticeFollowsSuccessfulInteractiveCommands(t *testing.T) {
	for _, test := range []struct {
		name     string
		args     []string
		services *recordingServices
		terminal bool
		notice   bool
	}{
		{
			name:     "plan on a terminal",
			args:     []string{"plan", "--client", "claude-code", "--plain"},
			services: &recordingServices{},
			terminal: true,
			notice:   true,
		},
		{
			name:     "failed plan on a terminal",
			args:     []string{"plan", "--client", "claude-code", "--plain"},
			services: &recordingServices{err: errors.New("plan failed")},
			terminal: true,
		},
		{
			name:     "plan redirected",
			args:     []string{"plan", "--client", "claude-code"},
			services: &recordingServices{},
		},
		{
			name:     "mcp run",
			args:     []string{"mcp", "run", "--server", "docs"},
			services: &recordingServices{},
			terminal: true,
		},
		{
			name:     "check on a terminal",
			args:     []string{"check", "--plain"},
			services: &recordingServices{},
			terminal: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			statePath := filepath.Join(t.TempDir(), "release-check")

			if err := os.WriteFile(statePath, []byte("v1.3.0\n"), 0o600); err != nil {
				t.Fatal(err)
			}

			var stdout, stderr bytes.Buffer

			cli.Run(context.Background(), test.args, t.TempDir(), test.services, cli.Options{
				Output:        &stdout,
				ErrorOutput:   &stderr,
				ErrorTerminal: cli.Terminal{IsTerminal: test.terminal},
				ReleaseCheck: &releasecheck.Checker{
					Version:   "v1.2.0",
					StatePath: statePath,
				},
			})

			if noticed := strings.Contains(stderr.String(), "OpenLune v1.3.0 is available; you are running v1.2.0."); noticed != test.notice {
				t.Fatalf("notice = %v, want %v; stderr=%q", noticed, test.notice, &stderr)
			}
		})
	}
}
