package state_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dominikbraun/openlune/internal/state"
)

func TestSkillExecutableWritesChecksAndRestoration(t *testing.T) {
	requirePOSIXFixture(t, "requires POSIX execute and sticky bits")

	root := t.TempDir()
	workspace, err := state.OpenWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	defer workspace.Close()

	executable, nonexecutable := true, false
	published := state.Snapshot{
		Exists:     true,
		Content:    []byte("script bytes"),
		Executable: &executable,
	}

	if err := workspace.ReplaceFile("script", state.Snapshot{}, published, 0755); err != nil {
		t.Fatal(err)
	}

	actual, err := workspace.ReadExecutable("script")
	if err != nil || !state.EqualSnapshot(actual, published) {
		t.Fatalf("executable snapshot = %#v, %v", actual, err)
	}

	if err := os.Chmod(filepath.Join(root, "script"), 0770|os.ModeSticky); err != nil {
		t.Fatal(err)
	}

	changed := published
	changed.Executable = &nonexecutable

	if err := workspace.ReplaceFile("script", published, changed, 0644); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(filepath.Join(root, "script"))
	if err != nil || info.Mode()&(os.ModePerm|os.ModeSticky) != 0670|os.ModeSticky {
		t.Fatalf("update did not preserve unrelated permissions: %v, %v", info, err)
	}

	if err := workspace.Check("script", published); err == nil {
		t.Fatal("owner-execute change was invisible to a tracked check")
	}

	if err := workspace.Check("script", state.Snapshot{
		Exists:  true,
		Content: published.Content,
	}); err != nil {
		t.Fatalf("ordinary content checks unexpectedly track permissions: %v", err)
	}

	if err := os.Chmod(filepath.Join(root, "script"), 0640|os.ModeSticky); err != nil {
		t.Fatal(err)
	}

	if err := workspace.Restore("script", changed, published, 0644); err != nil {
		t.Fatal(err)
	}

	info, err = os.Stat(filepath.Join(root, "script"))
	if err != nil || info.Mode()&(os.ModePerm|os.ModeSticky) != 0740|os.ModeSticky {
		t.Fatalf("rollback lost executable intent or current unrelated permissions: %v, %v", info, err)
	}
}

func TestSkillPublicationPreservesDetectedExecuteEdits(t *testing.T) {
	requirePOSIXFixture(t, "requires POSIX execute and sticky bits")

	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "new", true: "existing"}[existing], func(t *testing.T) {
			root := t.TempDir()
			workspace, err := state.OpenWorkspace(root)
			if err != nil {
				t.Fatal(err)
			}
			defer workspace.Close()

			executable := true
			published := state.Snapshot{
				Exists:     true,
				Content:    []byte("script"),
				Executable: &executable,
			}
			previous := state.Snapshot{}

			if existing {
				previous = published
			}

			if err := workspace.ReplaceFile("script", state.Snapshot{}, published, 0755); err != nil {
				t.Fatal(err)
			}

			if err := os.Chmod(filepath.Join(root, "script"), 0644); err != nil {
				t.Fatal(err)
			}

			if err := workspace.ReplaceFile("script", published, published, 0755); err == nil {
				t.Fatal("publication overwrote an execute edit after review")
			}

			if err := workspace.Restore("script", published, previous, 0755); err == nil {
				t.Fatal("rollback overwrote or removed an execute edit")
			}

			actual, err := workspace.ReadExecutable("script")
			if err != nil || !actual.Exists || actual.Executable == nil || *actual.Executable {
				t.Fatalf("execute edit was not preserved: %#v, %v", actual, err)
			}
		})
	}
}
