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
	"github.com/dominikbraun/openlune/internal/verification"
)

// Exercise argument parsing through OpenLune to an injected command service,
// including errors: the CLI must not turn failed work into successful output.
func TestCommandRouting(t *testing.T) {
	for _, command := range []string{"plan", "apply", "verify"} {
		t.Run(command, func(t *testing.T) {
			services := &recordingServices{err: errors.New("service rejected inputs")}
			app, err := openlune.New(openlune.Services{
				Planner:  services,
				Applier:  services,
				Verifier: services,
			})
			if err != nil {
				t.Fatal(err)
			}

			ctx := context.Background()
			root := t.TempDir()
			var stdout, stderr bytes.Buffer

			code := cli.Run(ctx, []string{command, "--manifest", "config/custom.yaml", "--client", "claude-code"}, root, app, cli.Options{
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

// Unwired verification must fail closed without persisting a choice or changing
// either repository configuration or the fake home.
func TestUnwiredServicesFailWithoutNativeWrites(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()

	t.Setenv("HOME", home)

	for _, dir := range []string{root, home} {
		if err := os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("user-owned instructions\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	beforeRoot, beforeHome := snapshot(t, root), snapshot(t, home)
	app, err := openlune.New(openlune.Services{
		Planner:  planning.Service{},
		Applier:  application.Service{},
		Verifier: verification.Service{},
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, command := range []string{"verify"} {
		var stdout, stderr bytes.Buffer

		code := cli.Run(context.Background(), []string{command, "--client", "copilot-cli"}, root, app, cli.Options{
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
	calls []call
	err   error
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

	return verification.Result{}, s.err
}
