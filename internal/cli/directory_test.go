package cli_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/dominikbraun/openlune/internal/cli"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/state"
)

func TestDirectoryRoutesConfigurationCommands(t *testing.T) {
	invocationRoot := t.TempDir()
	targetRoot := filepath.Join(invocationRoot, "team's project")
	if err := os.MkdirAll(filepath.Join(targetRoot, "config"), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(targetRoot, "config/manifest.yaml"), nil, 0600); err != nil {
		t.Fatal(err)
	}

	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	for _, command := range []string{"plan", "apply", "verify"} {
		for _, directoryFlag := range []string{"--directory", "-C"} {
			for _, directory := range []string{"team's project", targetRoot, "../" + filepath.Base(invocationRoot) + "/team's project"} {
				t.Run(command+"/"+directoryFlag+"/"+directory, func(t *testing.T) {
					services := &recordingServices{}
					ctx := context.Background()
					var stdout, stderr bytes.Buffer
					code := cli.Run(ctx, []string{command, directoryFlag, directory, "--client", "copilot", "--manifest", "config/manifest.yaml"}, invocationRoot, services, cli.Options{
						Output:      &stdout,
						ErrorOutput: &stderr,
					})
					want := call{
						command:        command,
						repositoryRoot: targetRoot,
						manifestPath:   "config/manifest.yaml",
						client:         client.Copilot,
						ctx:            ctx,
					}
					if code != 0 || !reflect.DeepEqual(services.calls, []call{want}) {
						t.Fatalf("code=%d calls=%#v stderr=%s", code, services.calls, &stderr)
					}

					actualDirectory, err := os.Getwd()
					if err != nil || actualDirectory != workingDirectory {
						t.Fatalf("process directory changed: %q, %v", actualDirectory, err)
					}
				})
			}
		}
	}
}

func TestInvalidDirectoryDoesNotWriteSelectionOrInvokeServices(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, command := range []string{"plan", "apply", "verify"} {
		for _, directory := range []string{"", "missing", "file"} {
			t.Run(command+"/"+directory, func(t *testing.T) {
				before := snapshot(t, root)
				services := &recordingServices{}
				var stdout, stderr bytes.Buffer
				code := cli.Run(context.Background(), []string{command, "--directory", directory, "--client", "copilot"}, root, services, cli.Options{
					Output:      &stdout,
					ErrorOutput: &stderr,
				})
				if code != 1 || !strings.Contains(stderr.String(), "project directory") || len(services.calls) != 0 || !equalSnapshots(before, snapshot(t, root)) {
					t.Fatalf("invalid target: code=%d calls=%v stdout=%s stderr=%s", code, services.calls, &stdout, &stderr)
				}
			})
		}
	}
}

func TestDirectoryUsesTargetManifestAndSavedSelection(t *testing.T) {
	fixtureRoot, app := workflow(t)
	invocationRoot := t.TempDir()
	targetRoot := filepath.Join(invocationRoot, "project")
	if err := os.Rename(fixtureRoot, targetRoot); err != nil {
		t.Fatal(err)
	}

	store := state.FileSelectionStore{}
	invocationSelection := state.Selection{
		Client:       client.ClaudeCode,
		ManifestPath: "invocation/manifest.yaml",
	}
	if err := store.SaveSelection(context.Background(), invocationRoot, invocationSelection); err != nil {
		t.Fatal(err)
	}

	invocationState := snapshot(t, filepath.Join(invocationRoot, ".openlune"))
	var stdout, stderr bytes.Buffer
	run := func(args ...string) int {
		stdout.Reset()
		stderr.Reset()

		return cli.Run(context.Background(), args, invocationRoot, app, cli.Options{
			Output:      &stdout,
			ErrorOutput: &stderr,
		})
	}

	if run("plan", "-C", "project", "--client", "copilot") != 0 {
		t.Fatal("default target plan failed", &stderr)
	}

	chosen, err := store.LoadSelection(context.Background(), targetRoot)
	if err != nil || chosen.Client != client.Copilot || chosen.ManifestPath != manifest.DefaultPath {
		t.Fatalf("target default selection = %#v, %v", chosen, err)
	}

	if run("apply", "--directory", targetRoot, "--yes") != 0 || run("verify", "-C", "project") != 0 {
		t.Fatal("target default workflow failed", &stdout, &stderr)
	}

	customDirectory := "team's config"
	customManifest := customDirectory + "/manifest.yaml"
	if err := os.Rename(filepath.Join(targetRoot, "openlune"), filepath.Join(targetRoot, customDirectory)); err != nil {
		t.Fatal(err)
	}

	if run("plan", "--directory", "project", "--manifest", customManifest) != 0 {
		t.Fatal("target custom plan failed", &stderr)
	}

	beforeVerify := snapshot(t, invocationRoot)
	if run("verify", "-C", "project", "--client", "claude-code") != 1 || !strings.Contains(stdout.String(), "not applied yet") {
		t.Fatal("target verify override failed", &stdout, &stderr)
	}

	if !equalSnapshots(beforeVerify, snapshot(t, invocationRoot)) {
		t.Fatal("target verify wrote files")
	}

	for _, args := range [][]string{
		{"apply", "-C", "project", "--yes"},
		{"verify", "--directory", targetRoot},
		{"plan", "-C", "project"},
		{"apply", "--directory", "project", "--yes"},
	} {
		if run(args...) != 0 {
			t.Fatalf("target saved choices failed for %v: %s / %s", args, &stdout, &stderr)
		}
	}

	chosen, err = store.LoadSelection(context.Background(), targetRoot)
	if err != nil || chosen.Client != client.Copilot || chosen.ManifestPath != customManifest {
		t.Fatalf("target choices were replaced: %#v, %v", chosen, err)
	}

	if !equalSnapshots(invocationState, snapshot(t, filepath.Join(invocationRoot, ".openlune"))) {
		t.Fatal("target commands changed invocation selection")
	}

	entries, err := os.ReadDir(invocationRoot)
	if err != nil || len(entries) != 2 {
		t.Fatalf("target commands created output outside the target: %v, %v", entries, err)
	}

	want, err := os.ReadFile(filepath.Join(targetRoot, customDirectory, "instructions.md"))
	if err != nil {
		t.Fatal(err)
	}

	actual, err := os.ReadFile(filepath.Join(targetRoot, ".github/copilot-instructions.md"))
	if err != nil || !bytes.Equal(actual, want) {
		t.Fatalf("target instructions = %q, %v", actual, err)
	}

	if err := os.Symlink("project", filepath.Join(invocationRoot, "project-link")); err != nil {
		if errors.Is(err, syscall.Errno(1314)) {
			t.Skip("symlink creation requires Windows Developer Mode or privilege")
		}
		t.Fatal(err)
	}

	if run("verify", "-C", "project-link") != 0 || run("apply", "-C", "project-link", "--yes") != 0 {
		t.Fatal("target directory alias did not reuse state", &stdout, &stderr)
	}
}
