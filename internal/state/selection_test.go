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

	if chosen, err := store.LoadSelection(ctx, root); err != nil || chosen != (state.Selection{}) {
		t.Fatalf("absent state: %#v, %v", chosen, err)
	}

	if _, err := os.Stat(filepath.Join(root, ".openlune")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read created state: %v", err)
	}

	if err := store.SaveSelection(ctx, root, choiceFor(client.Copilot)); err != nil {
		t.Fatal(err)
	}

	filename := filepath.Join(root, ".openlune/selection.json")
	content, err := os.ReadFile(filename)
	if err != nil || string(content) != "{\"version\":2,\"client\":\"copilot\",\"manifest\":\"config/custom.yaml\"}\n" {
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

	if err := store.SaveSelection(ctx, root, choiceFor(client.Copilot)); err != nil {
		t.Fatal(err)
	}

	after, err := os.Stat(filename)
	if err != nil || !os.SameFile(before, after) || !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("unchanged selection was rewritten: %v", err)
	}

	if err := store.SaveSelection(ctx, root, choiceFor(client.ClaudeCode)); err != nil {
		t.Fatal(err)
	}

	if chosen, err := store.LoadSelection(ctx, root); err != nil || chosen != choiceFor(client.ClaudeCode) {
		t.Fatalf("changed choice: %#v, %v", chosen, err)
	}

	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 0 {
		t.Fatalf("selection changed home: %v, %v", entries, err)
	}
}

func TestSelectionRejectsCorruptStateAndExplicitSaveRepairsChoice(t *testing.T) {
	for _, content := range []string{
		"", "null", "[]", "{", "{}",
		`{"version":2,"client":"copilot"}`,
		`{"version":2,"client":"copilot","manifest":null}`,
		`{"version":2,"client":"copilot","manifest":""}`,
		`{"version":2,"client":"copilot","manifest":"bad\u0000path"}`,
		`{"version":1,"client":"copilot","manifest":"custom.yaml"}`,
		`{"version":3,"client":"copilot","manifest":"custom.yaml"}`,
		`{"version":"1","client":"copilot"}`,
		`{"version":null,"client":"copilot"}`,
		`{"version":1,"client":null}`,
		`{"version":1,"client":"unknown"}`,
		`{"version":1,"client":"copilot-cli"}`,
		`{"version":2,"client":"copilot-cli","manifest":"custom/manifest.yaml"}`,
		`{"version":2,"client":"gemini-cli","manifest":"custom/manifest.yaml"}`,
		`{"version":1,"client":"copilot","other":true}`,
		`{"version":1,"client":"copilot"} {}`,
	} {
		t.Run(content, func(t *testing.T) {
			root := t.TempDir()
			writeState(t, root, content)
			store := state.FileSelectionStore{}

			if _, err := store.LoadSelection(context.Background(), root); err == nil || !strings.Contains(err.Error(), ".openlune/selection.json") {
				t.Fatalf("corrupt state accepted: %v", err)
			}

			before, err := os.ReadFile(filepath.Join(root, ".openlune/selection.json"))
			if err != nil || string(before) != content {
				t.Fatalf("read changed corrupt state: %v", err)
			}

			if err := store.SaveSelection(context.Background(), root, choiceFor(client.ClaudeCode)); err != nil {
				t.Fatal(err)
			}

			if chosen, err := store.LoadSelection(context.Background(), root); err != nil || chosen != choiceFor(client.ClaudeCode) {
				t.Fatalf("explicit choice did not repair selection: %#v, %v", chosen, err)
			}
		})
	}
}

func TestSelectionRejectsUnsafePaths(t *testing.T) {
	for _, scenario := range []string{"directory-link-outside", "directory-link-inside", "file-link-outside", "file-link-inside", "directory-is-file", "file-is-directory"} {
		t.Run(scenario, func(t *testing.T) {
			root, outside := t.TempDir(), t.TempDir()
			writeState(t, outside, `{"version":1,"client":"copilot"}`)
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

			if _, err := store.LoadSelection(context.Background(), root); err == nil {
				t.Fatal("read accepted unsafe state")
			}

			if err := store.SaveSelection(context.Background(), root, choiceFor(client.ClaudeCode)); err == nil {
				t.Fatal("save accepted unsafe state")
			}

			content, err := os.ReadFile(filepath.Join(outside, ".openlune/selection.json"))
			if err != nil || string(content) != `{"version":1,"client":"copilot"}` {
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

	if _, err := store.LoadSelection(ctx, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("load cancellation: %v", err)
	}

	if err := store.SaveSelection(ctx, root, choiceFor(client.ClaudeCode)); !errors.Is(err, context.Canceled) {
		t.Fatalf("save cancellation: %v", err)
	}

	for _, invalidRoot := range []string{"", filepath.Join(root, "absent")} {
		if _, err := store.LoadSelection(context.Background(), invalidRoot); err == nil {
			t.Fatalf("accepted invalid repository %q", invalidRoot)
		}
	}

	if err := store.SaveSelection(context.Background(), root, choiceFor("unknown")); err == nil {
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
			id := client.Copilot

			if index%2 == 0 {
				id = client.ClaudeCode
			}

			results <- store.SaveSelection(context.Background(), root, choiceFor(id))
		})
	}

	workers.Wait()
	close(results)
	successes := 0

	for err := range results {
		if err == nil {
			successes++
		} else if !strings.Contains(err.Error(), "changed since review") && !errors.Is(err, os.ErrExist) {
			t.Fatal(err)
		}
	}

	if chosen, err := store.LoadSelection(context.Background(), root); err != nil || !chosen.Client.Valid() || successes == 0 {
		t.Fatalf("atomic publication failed: %#v, %v, successes=%d", chosen, err, successes)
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

func choiceFor(id client.ID) state.Selection {
	return state.Selection{
		Client:       id,
		ManifestPath: "config/custom.yaml",
	}
}

func TestLegacySelectionReadDoesNotRewrite(t *testing.T) {
	root := t.TempDir()
	original := `{"version":1,"client":"copilot"}`
	writeState(t, root, original)
	chosen, err := (state.FileSelectionStore{}).LoadSelection(context.Background(), root)
	if err != nil || chosen.Client != client.Copilot || chosen.ManifestPath != "" {
		t.Fatalf("legacy choice: %#v, %v", chosen, err)
	}

	content, err := os.ReadFile(filepath.Join(root, ".openlune/selection.json"))
	if err != nil || string(content) != original {
		t.Fatalf("legacy read changed selection: %s, %v", content, err)
	}
}

func TestManifestOnlySelectionUpdate(t *testing.T) {
	root := t.TempDir()
	store := state.FileSelectionStore{}
	chosen := choiceFor(client.Copilot)

	if err := store.SaveSelection(context.Background(), root, chosen); err != nil {
		t.Fatal(err)
	}

	chosen.ManifestPath = "another team's/manifest.yaml"

	if err := store.SaveSelection(context.Background(), root, chosen); err != nil {
		t.Fatal(err)
	}

	saved, err := store.LoadSelection(context.Background(), root)
	if err != nil || saved != chosen {
		t.Fatalf("manifest update lost choices: %#v, %v", saved, err)
	}
}
