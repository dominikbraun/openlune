package state_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dominikbraun/openlune/internal/state"
)

func TestWindowsPublicationUpdateAndRollback(t *testing.T) {
	root := t.TempDir()
	workspace, err := state.OpenWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()

	first := state.Snapshot{
		Exists:  true,
		Content: []byte("first"),
	}
	second := state.Snapshot{
		Exists:  true,
		Content: []byte("second"),
	}

	if err := workspace.ReplaceFile("nested/output.json", state.Snapshot{}, first, 0600); err != nil {
		t.Fatal(err)
	}

	if err := workspace.ReplaceFile("nested/output.json", first, second, 0600); err != nil {
		t.Fatal(err)
	}

	if err := workspace.Restore("nested/output.json", second, first, 0600); err != nil {
		t.Fatal(err)
	}

	if err := workspace.Check("nested/output.json", first); err != nil {
		t.Fatal(err)
	}

	if err := workspace.Restore("nested/output.json", first, state.Snapshot{}, 0600); err != nil {
		t.Fatalf("synthetic Windows permission bits prevented rollback: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "nested/output.json")); !os.IsNotExist(err) {
		t.Fatalf("new publication was not removed: %v", err)
	}
}

func TestWindowsRollbackPreservesReadOnlyEdit(t *testing.T) {
	root := t.TempDir()
	workspace, err := state.OpenWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()

	published := state.Snapshot{
		Exists:  true,
		Content: []byte("preserve"),
	}
	if err := workspace.ReplaceFile("output.json", state.Snapshot{}, published, 0600); err != nil {
		t.Fatal(err)
	}

	filename := filepath.Join(root, "output.json")
	if err := os.Chmod(filename, 0400); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(filename, 0600)

	if err := workspace.Restore("output.json", published, state.Snapshot{}, 0600); err == nil {
		t.Fatal("rollback removed a file made read-only after publication")
	}

	if err := workspace.Check("output.json", published); err != nil {
		t.Fatalf("read-only file was not preserved: %v", err)
	}
}
