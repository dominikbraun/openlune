package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dominikbraun/openlune/internal/cli"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/state"
)

func TestCustomManifestSelectionWorkflow(t *testing.T) {
	root, app := workflow(t)
	customDirectory := "team's config"
	customManifest := customDirectory + "/manifest.yaml"
	if err := os.Rename(filepath.Join(root, "openlune"), filepath.Join(root, customDirectory)); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(root, "openlune"), 0700); err != nil {
		t.Fatal(err)
	}

	for name, content := range map[string]string{
		manifest.DefaultPath:       "version: \"0.1\"\ninstructions: {source: instructions.md}\n",
		"openlune/instructions.md": "Default manifest instructions.\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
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
	if run("plan", "--client", "copilot-cli", "--manifest", customManifest) != 0 {
		t.Fatal("custom plan failed", &stderr)
	}

	selectionPath := filepath.Join(root, ".openlune/selection.json")
	oldTime := time.Unix(1000000000, 0)
	if err := os.Chtimes(selectionPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{{"apply", "--yes"}, {"verify"}, {"plan"}, {"apply", "--yes"}} {
		if run(args...) != 0 {
			t.Fatalf("saved manifest was not reused by %v: %s / %s", args, &stdout, &stderr)
		}
	}

	generated, err := os.ReadFile(filepath.Join(root, ".github/copilot-instructions.md"))
	if err != nil {
		t.Fatal(err)
	}

	customInstructions, err := os.ReadFile(filepath.Join(root, customDirectory, "instructions.md"))
	if err != nil || !bytes.Equal(generated, customInstructions) {
		t.Fatalf("apply used the default manifest: %s, %v", generated, err)
	}

	info, err := os.Stat(selectionPath)
	if err != nil || !info.ModTime().Equal(oldTime) {
		t.Fatalf("reusing choices rewrote selection: %v", err)
	}

	customPath := filepath.Join(root, customManifest)
	if err := os.Rename(customPath, customPath+".moved"); err != nil {
		t.Fatal(err)
	}

	if run("plan") != 1 || !strings.Contains(stderr.String(), customManifest) {
		t.Fatal("missing saved manifest silently fell back to the default", &stdout, &stderr)
	}

	if err := os.Rename(customPath+".moved", customPath); err != nil {
		t.Fatal(err)
	}

	beforeVerify := snapshot(t, root)
	if run("verify", "--client", "claude-code", "--manifest", manifest.DefaultPath) != 1 || !strings.Contains(stdout.String(), "not been applied") {
		t.Fatal("verify did not use explicit overrides", &stdout, &stderr)
	}

	if !equalSnapshots(beforeVerify, snapshot(t, root)) {
		t.Fatal("verify overrides changed local state")
	}

	if run("verify") != 0 {
		t.Fatal("verify overrides replaced remembered choices", &stderr)
	}

	if run("apply", "--client", "claude-code", "--yes") != 0 {
		t.Fatal("client-only override lost custom manifest", &stderr)
	}

	claudeInstructions, err := os.ReadFile(filepath.Join(root, "CLAUDE.md"))
	if err != nil || !bytes.Equal(claudeInstructions, customInstructions) {
		t.Fatalf("switching clients used another manifest: %s, %v", claudeInstructions, err)
	}

	if run("plan", "--manifest", manifest.DefaultPath) != 0 {
		t.Fatal("could not reset to default manifest", &stderr)
	}

	chosen, err := (state.FileSelectionStore{}).LoadSelection(context.Background(), root)
	if err != nil || chosen.Client != client.ClaudeCode || chosen.ManifestPath != manifest.DefaultPath {
		t.Fatalf("manifest-only override lost client or did not persist: %#v, %v", chosen, err)
	}

	if run("apply", "--yes") != 0 {
		t.Fatal("default manifest was not remembered", &stderr)
	}

	claudeInstructions, err = os.ReadFile(filepath.Join(root, "CLAUDE.md"))
	if err != nil || string(claudeInstructions) != "Default manifest instructions.\n" {
		t.Fatalf("reset did not use default instructions: %s, %v", claudeInstructions, err)
	}
}

func TestLegacyClientSelectionUsesDefaultWithoutRewriting(t *testing.T) {
	root, app := workflow(t)
	if err := os.Mkdir(filepath.Join(root, ".openlune"), 0700); err != nil {
		t.Fatal(err)
	}

	selectionPath := filepath.Join(root, ".openlune/selection.json")
	original := []byte(`{"version":1,"client":"copilot-cli"}`)
	if err := os.WriteFile(selectionPath, original, 0600); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{{"plan"}, {"apply", "--yes"}, {"verify"}} {
		var stdout, stderr bytes.Buffer
		code := cli.Run(context.Background(), args, root, app, cli.Options{
			Output:      &stdout,
			ErrorOutput: &stderr,
		})
		if code != 0 {
			t.Fatalf("legacy %v failed: %s", args, &stderr)
		}
	}

	content, err := os.ReadFile(selectionPath)
	if err != nil || !bytes.Equal(content, original) {
		t.Fatalf("legacy selection rewritten: %s, %v", content, err)
	}
}

func TestUnsafeManifestChoiceDoesNotReplaceSavedSelection(t *testing.T) {
	root, app := workflow(t)
	store := state.FileSelectionStore{}
	original := state.Selection{
		Client:       client.CopilotCLI,
		ManifestPath: manifest.DefaultPath,
	}
	if err := store.SaveSelection(context.Background(), root, original); err != nil {
		t.Fatal(err)
	}

	before := snapshot(t, root)
	var stdout, stderr bytes.Buffer
	code := cli.Run(context.Background(), []string{"plan", "--manifest", "../outside.yaml"}, root, app, cli.Options{
		Output:      &stdout,
		ErrorOutput: &stderr,
	})
	if code != 1 || !equalSnapshots(before, snapshot(t, root)) {
		t.Fatalf("invalid manifest changed state: %d, %s", code, &stderr)
	}
}
