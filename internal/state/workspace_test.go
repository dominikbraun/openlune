package state_test

import (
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
