package state_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dominikbraun/openlune/internal/state"
)

func TestLocalMetadataJSON(t *testing.T) {
	for _, content := range []string{
		`{"Unknown":1}`,
		`{"Version":1} {"Version":1}`,
	} {
		var target struct {
			Version int
			Nested  struct{ Field int }
		}

		if err := state.DecodeJSON([]byte(content), &target); err == nil {
			t.Fatalf("accepted invalid workflow JSON: %s", content)
		}
	}
}

func TestWorkspaceRestorePreservesExistingPermissionsAndEdits(t *testing.T) {
	requirePOSIXFixture(t, "requires POSIX permission and sticky bits")

	root := t.TempDir()
	workspace, err := state.OpenWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()

	previous := state.Snapshot{
		Exists:  true,
		Content: []byte("previous"),
	}
	published := state.Snapshot{
		Exists:  true,
		Content: []byte("published"),
	}
	if err := workspace.Replace("existing.md", state.Snapshot{}, previous.Content, 0644); err != nil {
		t.Fatal(err)
	}

	if err := workspace.Replace("existing.md", previous, published.Content, 0644); err != nil {
		t.Fatal(err)
	}

	currentMode := os.FileMode(0600) | os.ModeSticky
	if err := os.Chmod(filepath.Join(root, "existing.md"), currentMode); err != nil {
		t.Fatal(err)
	}

	if err := workspace.Restore("existing.md", published, previous, 0644); err != nil {
		t.Fatal(err)
	}

	actual, err := workspace.Read("existing.md")
	if err != nil || !state.EqualSnapshot(actual, previous) {
		t.Fatalf("restored content: %+v, %v", actual, err)
	}

	info, err := os.Stat(filepath.Join(root, "existing.md"))
	if err != nil || info.Mode()&(os.ModePerm|os.ModeSticky) != currentMode {
		t.Fatalf("lost current permissions: %v, %v", info, err)
	}

	if err := workspace.Restore("existing.md", published, previous, 0644); err == nil {
		t.Fatal("restored over changed contents")
	}
}

func TestWorkspaceRestoreRejectsReplacementSymlink(t *testing.T) {
	for _, existed := range []bool{false, true} {
		t.Run(map[bool]string{false: "new", true: "existing"}[existed], func(t *testing.T) {
			root := t.TempDir()
			workspace, err := state.OpenWorkspace(root)
			if err != nil {
				t.Fatal(err)
			}
			defer workspace.Close()

			if err := os.WriteFile(filepath.Join(root, "user.md"), []byte("user content"), 0644); err != nil {
				t.Fatal(err)
			}

			symlink(t, "user.md", filepath.Join(root, "output.md"))

			published := state.Snapshot{
				Exists:  true,
				Content: []byte("published"),
			}
			previous := state.Snapshot{
				Exists:  existed,
				Content: []byte("previous"),
			}
			if err := workspace.Restore("output.md", published, previous, 0644); err == nil {
				t.Fatal("restored a replacement symlink")
			}

			if target, err := os.Readlink(filepath.Join(root, "output.md")); err != nil || target != "user.md" {
				t.Fatalf("changed symlink: %q, %v", target, err)
			}

			if content, err := os.ReadFile(filepath.Join(root, "user.md")); err != nil || string(content) != "user content" {
				t.Fatalf("changed user file: %q, %v", content, err)
			}
		})
	}
}

func TestWorkspaceConditionalPublication(t *testing.T) {
	root := t.TempDir()
	workspace, err := state.OpenWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()

	desired := state.Snapshot{
		Exists:  true,
		Content: []byte("generated\n"),
	}

	if err := workspace.Replace("nested/file.md", state.Snapshot{}, desired.Content, 0644); err != nil {
		t.Fatal(err)
	}

	if err := workspace.Replace("nested/file.md", state.Snapshot{}, desired.Content, 0644); err == nil {
		t.Fatal("replaced an existing unowned file")
	}

	edited := desired
	edited.Content = []byte("user edit\n")

	if err := workspace.Replace("nested/file.md", desired, edited.Content, 0644); err != nil {
		t.Fatal(err)
	}

	if err := workspace.Replace("nested/file.md", desired, desired.Content, 0644); err == nil {
		t.Fatal("overwrote an intervening edit")
	}

	for _, name := range []string{"../escape", "a/../b", "/absolute", "a\\b", "a:b", "."} {
		if err := workspace.Replace(name, state.Snapshot{}, desired.Content, 0644); err == nil {
			t.Fatalf("accepted unsafe path %q", name)
		}
	}
}

// The state directory ignores itself from the first record written to it, so
// no repository has to. A file the contributor put there stays theirs.
func TestStateDirectoryIgnoresItself(t *testing.T) {
	root := t.TempDir()
	workspace, err := state.OpenWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()

	if err := workspace.Replace("CLAUDE.md", state.Snapshot{}, []byte("generated"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(root, ".openlune")); !os.IsNotExist(err) {
		t.Fatalf("an output outside the state directory created it: %v", err)
	}

	if err := workspace.Replace(".openlune/ownership.json", state.Snapshot{}, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}

	ignore := filepath.Join(root, ".openlune", ".gitignore")
	if content, err := os.ReadFile(ignore); err != nil || string(content) != "*\n" {
		t.Fatalf("state ignore file = %q, %v", content, err)
	}

	if err := os.WriteFile(ignore, []byte("own rules\n"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := workspace.Replace(".openlune/selection.json", state.Snapshot{}, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}

	if content, err := os.ReadFile(ignore); err != nil || string(content) != "own rules\n" {
		t.Fatalf("contributor's ignore file = %q, %v", content, err)
	}
}
