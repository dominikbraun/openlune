package application

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

type publicationTestWorkspace struct {
	*state.Workspace
	beforeReplace func(string) error
	afterReplace  func(string)
	beforeRestore func(string) error
	restored      []string
}

func (workspace *publicationTestWorkspace) ReplaceFile(name string, before, after state.Snapshot, mode os.FileMode) error {
	if workspace.beforeReplace != nil {
		if err := workspace.beforeReplace(name); err != nil {
			return err
		}
	}

	if err := workspace.Workspace.ReplaceFile(name, before, after, mode); err != nil {
		return err
	}

	if workspace.afterReplace != nil {
		workspace.afterReplace(name)
	}

	return nil
}

func (workspace *publicationTestWorkspace) Restore(name string, published, previous state.Snapshot, mode os.FileMode) error {
	workspace.restored = append(workspace.restored, name)
	if workspace.beforeRestore != nil {
		if err := workspace.beforeRestore(name); err != nil {
			return err
		}
	}

	return workspace.Workspace.Restore(name, published, previous, mode)
}

func publicationFixture(t *testing.T) (string, *publicationTestWorkspace) {
	t.Helper()
	root := t.TempDir()
	workspace, err := state.OpenWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { workspace.Close() })

	return root, &publicationTestWorkspace{Workspace: workspace}
}

func publicationSnapshot(content string) state.Snapshot {
	return state.Snapshot{
		Exists:  true,
		Content: []byte(content),
	}
}

func publicationChange(name string, before state.Snapshot) planning.Change {
	return planning.Change{
		File:   artifact.File{Path: name},
		Before: before,
		After:  publicationSnapshot("new " + name),
	}
}

func assertPublicationContent(t *testing.T, workspace *publicationTestWorkspace, name string, expected state.Snapshot) {
	t.Helper()
	actual, err := workspace.Read(name)
	if err != nil || !state.EqualSnapshot(actual, expected) {
		t.Fatalf("%s: got %+v, %v; want %+v", name, actual, err, expected)
	}
}

func TestSkillPublicationFailureRestoresExecuteIntent(t *testing.T) {
	for _, mutation := range []string{"none", "unrelated permissions", "owner execute"} {
		t.Run(mutation, func(t *testing.T) {
			root, workspace := publicationFixture(t)
			executable, nonexecutable := true, false
			previous := state.Snapshot{
				Exists:     true,
				Content:    []byte("old script"),
				Executable: &nonexecutable,
			}
			published := state.Snapshot{
				Exists:     true,
				Content:    []byte("new script"),
				Executable: &executable,
			}

			if err := workspace.ReplaceFile("script", state.Snapshot{}, previous, 0644); err != nil {
				t.Fatal(err)
			}

			workspace.beforeReplace = func(name string) error {
				if name != planning.OwnershipPath {
					return nil
				}

				mode := os.FileMode(0744)
				if mutation == "unrelated permissions" {
					mode = 0770 | os.ModeSticky
				} else if mutation == "owner execute" {
					mode = 0644
				}

				if err := os.Chmod(filepath.Join(root, "script"), mode); err != nil {
					t.Fatal(err)
				}

				return errors.New("ownership publication failed")
			}

			current := planning.Result{Changes: []planning.Change{
				{
					File: artifact.File{
						Resource:   spec.Resource{Kind: spec.SkillKind},
						Path:       "script",
						Executable: &executable,
					},
					Before: previous,
					After:  published,
				},
				{
					File: artifact.File{
						Path:       "new-script",
						Executable: &executable,
					},
					After: published,
				},
			}}
			result, err := publish(context.Background(), workspace, current, Result{})
			if err == nil || result.Changed != 2 || !strings.Contains(err.Error(), "ownership publication failed") {
				t.Fatalf("publication failure = %#v, %v", result, err)
			}

			if _, err := os.Stat(filepath.Join(root, "new-script")); !os.IsNotExist(err) {
				t.Fatal("new executable file was not removed during rollback")
			}

			actual, readError := workspace.ReadExecutable("script")
			if mutation == "owner execute" {
				if readError != nil || string(actual.Content) != "new script" || *actual.Executable || !strings.Contains(err.Error(), "manual repair required") {
					t.Fatalf("rollback overwrote a detected execute edit: %#v, %v", actual, err)
				}

				return
			}

			if readError != nil || !state.EqualSnapshot(actual, previous) {
				t.Fatalf("prior executable intent was not restored: %#v, %v", actual, readError)
			}

			if mutation == "unrelated permissions" {
				info, err := os.Stat(filepath.Join(root, "script"))
				if err != nil || info.Mode()&(os.ModePerm|os.ModeSticky) != 0670|os.ModeSticky {
					t.Fatalf("rollback lost unrelated current permissions: %v, %v", info, err)
				}
			}
		})
	}
}

func TestPublicationOwnershipFailureRestoresAllCompletedWrites(t *testing.T) {
	root, workspace := publicationFixture(t)
	oldLock := publicationSnapshot("old lock")
	oldConfig := publicationSnapshot("old configuration")
	oldOwnership := publicationSnapshot("old ownership")
	for name, snapshot := range map[string]state.Snapshot{
		"openlune.lock":        oldLock,
		"existing.md":          oldConfig,
		planning.OwnershipPath: oldOwnership,
	} {
		if err := workspace.Replace(name, state.Snapshot{}, snapshot.Content, 0640); err != nil {
			t.Fatal(err)
		}
	}

	failure := errors.New("ownership publication failed")
	workspace.beforeReplace = func(name string) error {
		if name == planning.OwnershipPath {
			return failure
		}

		return nil
	}
	current := planning.Result{
		Ownership: oldOwnership,
		Changes: []planning.Change{
			publicationChange("existing.md", oldConfig),
			publicationChange("nested/new.md", state.Snapshot{}),
		},
		MCP: mcp.Plan{
			LockPath:    "openlune.lock",
			BeforeLock:  oldLock,
			LockContent: []byte("new lock"),
		},
	}
	result, err := publish(t.Context(), workspace, current, Result{Installed: 2})
	if !errors.Is(err, failure) || result.Changed != 2 || result.OwnershipChanged || result.Installed != 2 || !strings.Contains(err.Error(), "restored or removed 3 of 3") {
		t.Fatalf("publication failure: %+v, %v", result, err)
	}

	assertPublicationContent(t, workspace, "openlune.lock", oldLock)
	assertPublicationContent(t, workspace, "existing.md", oldConfig)
	assertPublicationContent(t, workspace, "nested/new.md", state.Snapshot{})
	assertPublicationContent(t, workspace, planning.OwnershipPath, oldOwnership)
	if !reflect.DeepEqual(workspace.restored, []string{"nested/new.md", "existing.md", "openlune.lock"}) {
		t.Fatalf("rollback order: %v", workspace.restored)
	}

	info, err := os.Stat(filepath.Join(root, "existing.md"))
	if err != nil || info.Mode().Perm() != 0640 {
		t.Fatalf("restored permissions: %v, %v", info, err)
	}

	if info, err := os.Stat(filepath.Join(root, "nested")); err != nil || !info.IsDir() {
		t.Fatalf("created directory was removed: %v", err)
	}
}

func TestPublicationCancellationAndCommitCutoff(t *testing.T) {
	for _, cancelAfter := range []string{"first.md", planning.OwnershipPath} {
		t.Run(cancelAfter, func(t *testing.T) {
			_, workspace := publicationFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			workspace.afterReplace = func(name string) {
				if name == cancelAfter {
					cancel()
				}
			}
			current := planning.Result{Changes: []planning.Change{
				publicationChange("first.md", state.Snapshot{}),
				publicationChange("second.md", state.Snapshot{}),
			}}
			result, err := publish(ctx, workspace, current, Result{})
			if cancelAfter == "first.md" {
				if !errors.Is(err, context.Canceled) || result.Changed != 1 || result.OwnershipChanged {
					t.Fatalf("cancellation: %+v, %v", result, err)
				}

				assertPublicationContent(t, workspace, "first.md", state.Snapshot{})
				assertPublicationContent(t, workspace, "second.md", state.Snapshot{})
				assertPublicationContent(t, workspace, planning.OwnershipPath, state.Snapshot{})
				return
			}

			if err != nil || !result.OwnershipChanged || result.Changed != 2 || len(workspace.restored) != 0 {
				t.Fatalf("committed publication: %+v, %v", result, err)
			}

			for _, change := range current.Changes {
				assertPublicationContent(t, workspace, change.File.Path, change.After)
			}
		})
	}
}

func TestPublicationRollbackPreservesEditsAndContinues(t *testing.T) {
	for _, mutation := range []string{"content", "permissions", "special permissions", "restore failure"} {
		t.Run(mutation, func(t *testing.T) {
			root, workspace := publicationFixture(t)
			failure := errors.New("publication failed")
			undoFailure := errors.New("cleanup failed")
			workspace.beforeReplace = func(name string) error {
				if name != planning.OwnershipPath {
					return nil
				}

				var err error
				switch mutation {
				case "content":
					err = os.WriteFile(filepath.Join(root, "edited.md"), []byte("user edit"), 0644)
				case "permissions":
					err = os.Chmod(filepath.Join(root, "edited.md"), 0600)
				case "special permissions":
					err = os.Chmod(filepath.Join(root, "edited.md"), 0644|os.ModeSticky)
				}
				if err != nil {
					t.Fatal(err)
				}

				return failure
			}
			workspace.beforeRestore = func(name string) error {
				if mutation == "restore failure" && name == "edited.md" {
					return undoFailure
				}

				return nil
			}
			current := planning.Result{Changes: []planning.Change{
				publicationChange("first.md", state.Snapshot{}),
				publicationChange("edited.md", state.Snapshot{}),
				publicationChange("last.md", state.Snapshot{}),
			}}
			result, err := publish(t.Context(), workspace, current, Result{})
			if !errors.Is(err, failure) || result.Changed != 3 || !strings.Contains(err.Error(), "restored or removed 2 of 3") || !strings.Contains(err.Error(), `manual repair required for "edited.md"`) {
				t.Fatalf("incomplete rollback: %+v, %v", result, err)
			}

			if mutation == "restore failure" && !errors.Is(err, undoFailure) {
				t.Fatalf("lost rollback error: %v", err)
			}

			assertPublicationContent(t, workspace, "first.md", state.Snapshot{})
			assertPublicationContent(t, workspace, "last.md", state.Snapshot{})
			expected := current.Changes[1].After
			if mutation == "content" {
				expected = publicationSnapshot("user edit")
			}

			assertPublicationContent(t, workspace, "edited.md", expected)
			if mutation == "permissions" {
				info, err := os.Stat(filepath.Join(root, "edited.md"))
				if err != nil || info.Mode().Perm() != 0600 {
					t.Fatalf("lost permission edit: %v, %v", info, err)
				}
			}
			if mutation == "special permissions" {
				info, err := os.Stat(filepath.Join(root, "edited.md"))
				if err != nil || info.Mode()&os.ModeSticky == 0 {
					t.Fatalf("lost special permission edit: %v, %v", info, err)
				}
			}
		})
	}
}

func TestPublicationCancellationAfterSharedLock(t *testing.T) {
	for _, failCleanup := range []bool{false, true} {
		t.Run(map[bool]string{false: "restored", true: "cleanup failure"}[failCleanup], func(t *testing.T) {
			_, workspace := publicationFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			workspace.afterReplace = func(name string) {
				if name == "openlune.lock" {
					cancel()
				}
			}
			cleanupFailure := errors.New("cannot remove lock")
			workspace.beforeRestore = func(name string) error {
				if failCleanup {
					return cleanupFailure
				}

				return nil
			}
			current := planning.Result{
				Changes: []planning.Change{publicationChange("config.md", state.Snapshot{})},
				MCP: mcp.Plan{
					LockPath:    "openlune.lock",
					LockContent: []byte("new lock"),
				},
			}
			result, err := publish(ctx, workspace, current, Result{})
			if !errors.Is(err, context.Canceled) || result.Changed != 0 || result.OwnershipChanged || failCleanup != errors.Is(err, cleanupFailure) {
				t.Fatalf("canceled lock publication: %+v, %v", result, err)
			}

			expected := state.Snapshot{}
			if failCleanup {
				expected = publicationSnapshot("new lock")
			}

			assertPublicationContent(t, workspace, "openlune.lock", expected)
			assertPublicationContent(t, workspace, "config.md", state.Snapshot{})
			assertPublicationContent(t, workspace, planning.OwnershipPath, state.Snapshot{})
		})
	}
}

func TestPublicationSharedLockWithoutOwnershipChanges(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "failure"}[fail], func(t *testing.T) {
			_, workspace := publicationFixture(t)
			failure := errors.New("lock publication failed")
			workspace.beforeReplace = func(name string) error {
				if name != "openlune.lock" {
					t.Fatalf("unexpected publication: %s", name)
				}

				if fail {
					return failure
				}

				return nil
			}
			current := planning.Result{MCP: mcp.Plan{
				LockPath:    "openlune.lock",
				LockContent: []byte("new lock"),
			}}
			result, err := publish(t.Context(), workspace, current, Result{})
			if result.Changed != 0 || result.OwnershipChanged || fail != errors.Is(err, failure) {
				t.Fatalf("lock-only publication: %+v, %v", result, err)
			}

			expected := publicationSnapshot("new lock")
			if fail {
				expected = state.Snapshot{}
			}

			assertPublicationContent(t, workspace, "openlune.lock", expected)
			assertPublicationContent(t, workspace, planning.OwnershipPath, state.Snapshot{})
		})
	}
}
