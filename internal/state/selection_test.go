package state_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/state"
)

func TestSelectionRoundTripAndUnchangedSave(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	store := state.FileSelectionStore{}
	ctx := context.Background()

	if id, err := store.LoadClient(ctx, root); err != nil || id != "" {
		t.Fatalf("absent state: %q, %v", id, err)
	}

	if _, err := os.Stat(filepath.Join(root, ".openlune")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read created state: %v", err)
	}

	if err := store.SaveClient(ctx, root, client.CopilotCLI); err != nil {
		t.Fatal(err)
	}

	filename := filepath.Join(root, ".openlune/selection.json")
	content, err := os.ReadFile(filename)

	if err != nil || string(content) != "{\"version\":1,\"client\":\"copilot-cli\"}\n" {
		t.Fatalf("stored state: %q, %v", content, err)
	}

	for name, mode := range map[string]os.FileMode{
		filepath.Join(root, ".openlune"): 0700,
		filename:                         0600,
	} {
		info, err := os.Stat(name)

		if err != nil || info.Mode().Perm() != mode {
			t.Fatalf("permissions %q: %v, %v", name, info, err)
		}
	}

	oldTime := time.Unix(1000000000, 0)

	if err := os.Chtimes(filename, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	before, err := os.Stat(filename)

	if err != nil {
		t.Fatal(err)
	}

	if err := store.SaveClient(ctx, root, client.CopilotCLI); err != nil {
		t.Fatal(err)
	}

	after, err := os.Stat(filename)

	if err != nil || !os.SameFile(before, after) || !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("unchanged selection was rewritten: %v", err)
	}

	if err := store.SaveClient(ctx, root, client.ClaudeCode); err != nil {
		t.Fatal(err)
	}

	if id, err := store.LoadClient(ctx, root); err != nil || id != client.ClaudeCode {
		t.Fatalf("changed choice: %q, %v", id, err)
	}

	entries, err := os.ReadDir(home)

	if err != nil || len(entries) != 0 {
		t.Fatalf("selection changed home: %v, %v", entries, err)
	}
}

func TestSelectionRejectsCorruptStateAndExplicitSaveRepairsChoice(t *testing.T) {
	for _, content := range []string{
		"", "null", "[]", "{", "{}",
		`{"version":2,"client":"copilot-cli"}`,
		`{"version":"1","client":"copilot-cli"}`,
		`{"version":null,"client":"copilot-cli"}`,
		`{"version":1,"client":null}`,
		`{"version":1,"client":"unknown"}`,
		`{"version":1,"client":"copilot-cli","other":true}`,
		`{"version":1,"version":1,"client":"copilot-cli"}`,
		`{"version":1,"client":"copilot-cli","client":"claude-code"}`,
		`{"version":1,"client":"copilot-cli"} {}`,
	} {
		t.Run(content, func(t *testing.T) {
			root := t.TempDir()
			writeState(t, root, content)
			store := state.FileSelectionStore{}

			if _, err := store.LoadClient(context.Background(), root); err == nil || !strings.Contains(err.Error(), ".openlune/selection.json") {
				t.Fatalf("corrupt state accepted: %v", err)
			}

			before, err := os.ReadFile(filepath.Join(root, ".openlune/selection.json"))

			if err != nil || string(before) != content {
				t.Fatalf("read changed corrupt state: %v", err)
			}

			if err := store.SaveClient(context.Background(), root, client.ClaudeCode); err != nil {
				t.Fatal(err)
			}

			if id, err := store.LoadClient(context.Background(), root); err != nil || id != client.ClaudeCode {
				t.Fatalf("explicit choice did not repair selection: %q, %v", id, err)
			}
		})
	}
}

func TestSelectionRejectsUnsafePaths(t *testing.T) {
	for _, scenario := range []string{"directory-link-outside", "directory-link-inside", "file-link-outside", "file-link-inside", "directory-is-file", "file-is-directory"} {
		t.Run(scenario, func(t *testing.T) {
			root, outside := t.TempDir(), t.TempDir()
			writeState(t, outside, `{"version":1,"client":"copilot-cli"}`)
			stateDirectory := filepath.Join(root, ".openlune")

			switch scenario {
			case "directory-link-outside":
				symlink(t, filepath.Join(outside, ".openlune"), stateDirectory)
			case "directory-link-inside":
				if err := os.Mkdir(filepath.Join(root, "other"), 0700); err != nil {
					t.Fatal(err)
				}

				symlink(t, "other", stateDirectory)
			case "directory-is-file":
				if err := os.WriteFile(stateDirectory, []byte("user-owned"), 0600); err != nil {
					t.Fatal(err)
				}
			default:
				if err := os.Mkdir(stateDirectory, 0700); err != nil {
					t.Fatal(err)
				}

				filename := filepath.Join(stateDirectory, "selection.json")

				if scenario == "file-is-directory" {
					if err := os.Mkdir(filename, 0700); err != nil {
						t.Fatal(err)
					}
				} else if scenario == "file-link-outside" {
					symlink(t, filepath.Join(outside, ".openlune/selection.json"), filename)
				} else {
					if err := os.WriteFile(filepath.Join(stateDirectory, "other.json"), []byte("user-owned"), 0600); err != nil {
						t.Fatal(err)
					}

					symlink(t, "other.json", filename)
				}
			}

			store := state.FileSelectionStore{}

			if _, err := store.LoadClient(context.Background(), root); err == nil {
				t.Fatal("read accepted unsafe state")
			}

			if err := store.SaveClient(context.Background(), root, client.ClaudeCode); err == nil {
				t.Fatal("save accepted unsafe state")
			}

			content, err := os.ReadFile(filepath.Join(outside, ".openlune/selection.json"))

			if err != nil || string(content) != `{"version":1,"client":"copilot-cli"}` {
				t.Fatalf("changed outside state: %q, %v", content, err)
			}
		})
	}
}

func TestSelectionValidationAndCancellation(t *testing.T) {
	store := state.FileSelectionStore{}
	root := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := store.LoadClient(ctx, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("load cancellation: %v", err)
	}

	if err := store.SaveClient(ctx, root, client.ClaudeCode); !errors.Is(err, context.Canceled) {
		t.Fatalf("save cancellation: %v", err)
	}

	for _, invalidRoot := range []string{"", filepath.Join(root, "absent")} {
		if _, err := store.LoadClient(context.Background(), invalidRoot); err == nil {
			t.Fatalf("accepted invalid repository %q", invalidRoot)
		}
	}

	if err := store.SaveClient(context.Background(), root, "unknown"); err == nil {
		t.Fatal("saved invalid client")
	}

	entries, err := os.ReadDir(root)

	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid/canceled save mutated repository: %v", err)
	}
}

func TestConcurrentSelectionPublication(t *testing.T) {
	root := t.TempDir()
	store := state.FileSelectionStore{}
	var workers sync.WaitGroup
	results := make(chan error, 12)

	for index := range 12 {
		workers.Go(func() {
			id := client.CopilotCLI

			if index%2 == 0 {
				id = client.ClaudeCode
			}

			results <- store.SaveClient(context.Background(), root, id)
		})
	}

	workers.Wait()
	close(results)
	successes := 0

	for err := range results {
		if err == nil {
			successes++
		} else if !strings.Contains(err.Error(), "changed while opening") {
			t.Fatal(err)
		}
	}

	if id, err := store.LoadClient(context.Background(), root); err != nil || !id.Valid() || successes == 0 {
		t.Fatalf("atomic publication failed: %q, %v, successes=%d", id, err, successes)
	}

	entries, err := os.ReadDir(filepath.Join(root, ".openlune"))

	if err != nil || len(entries) != 1 || entries[0].Name() != "selection.json" {
		t.Fatalf("temporary files remained: %v, %v", entries, err)
	}
}

func writeState(t *testing.T, root, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Join(root, ".openlune"), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, ".openlune/selection.json"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, filename string) {
	t.Helper()

	if err := os.Symlink(target, filename); err != nil {
		t.Fatal(err)
	}
}
