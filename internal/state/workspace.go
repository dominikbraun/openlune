package state

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
)

const permissionBits = os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky

const stateDirectory = ".openlune"

// Snapshot records file existence, contents and an optional owner-execute bit.
// Nil means permissions are untracked, distinct from observed or requested false.
type Snapshot struct {
	Exists     bool
	Content    []byte
	Executable *bool
}

// Workspace reads and writes files within a repository for one operation.
// It rejects existing symlinks in file paths. It does not protect against concurrent
// directory replacement or guarantee that writes survive a power loss.
type Workspace struct {
	root *os.Root
}

func OpenWorkspace(repositoryRoot string) (*Workspace, error) {
	if repositoryRoot == "" {
		return nil, fmt.Errorf("repository root is required")
	}

	root, err := os.OpenRoot(repositoryRoot)
	if err != nil {
		return nil, fmt.Errorf("open repository: %w", err)
	}

	return &Workspace{root: root}, nil
}

func (w *Workspace) Close() error { return w.root.Close() }

func (w *Workspace) check(name string) error {
	if name == "." || name != path.Clean(name) || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\:\x00") {
		return fmt.Errorf("unsafe path %q", name)
	}

	components := strings.Split(name, "/")

	for index, component := range components {
		if component == ".." {
			return fmt.Errorf("unsafe path %q", name)
		}

		current := strings.Join(components[:index+1], "/")
		info, err := w.root.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("inspect %s: %w", current, err)
		}

		if info.Mode()&os.ModeSymlink != 0 || index < len(components)-1 && !info.IsDir() {
			return fmt.Errorf("unsafe path %s: symlinks and non-directory parents are forbidden", current)
		}
	}

	return nil
}

func (w *Workspace) Read(name string) (Snapshot, error) {
	return w.read(name, false)
}

// ReadExecutable reads a file and records its owner-execute bit. Missing files
// have no executable observation. Other permission bits are not review inputs.
func (w *Workspace) ReadExecutable(name string) (Snapshot, error) {
	return w.read(name, true)
}

func (w *Workspace) read(name string, trackExecutable bool) (Snapshot, error) {
	if err := w.check(name); err != nil {
		return Snapshot{}, err
	}

	info, err := w.root.Stat(name)
	if errors.Is(err, os.ErrNotExist) {
		return Snapshot{}, nil
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("inspect %s: %w", name, err)
	}

	if !info.Mode().IsRegular() {
		return Snapshot{}, fmt.Errorf("%s must be a regular file", name)
	}

	content, err := w.root.ReadFile(name)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read %s: %w", name, err)
	}

	snapshot := Snapshot{
		Exists:  true,
		Content: content,
	}

	if trackExecutable {
		executable := info.Mode()&0100 != 0
		snapshot.Executable = &executable
	}

	return snapshot, nil
}

func EqualSnapshot(left, right Snapshot) bool {
	if (left.Executable == nil) != (right.Executable == nil) {
		return false
	}

	return left.Exists == right.Exists && bytes.Equal(left.Content, right.Content) && (left.Executable == nil || *left.Executable == *right.Executable)
}

func (w *Workspace) Check(name string, expected Snapshot) error {
	actual, err := w.read(name, expected.Executable != nil)
	if err != nil {
		return err
	}

	if !EqualSnapshot(actual, expected) {
		return fmt.Errorf("%s changed since review; replan", name)
	}

	return nil
}

// Replace checks the observed contents, then publishes one complete file.
// Mode applies to new files; existing files keep their permissions.
// Creating a file fails if the destination exists. Updates use rename, so an
// editor can still change the file between the final check and replacement.
// Replace does not delete files, roll back writes or group files into a transaction.
func (w *Workspace) Replace(name string, expected Snapshot, content []byte, mode os.FileMode) error {
	return w.ReplaceFile(name, expected, Snapshot{
		Exists:  true,
		Content: content,
	}, mode)
}

// ReplaceFile publishes a complete desired file after checking its
// observed contents and optional owner-execute bit. Mode supplies permissions for
// new files. Updates preserve current permissions except for an explicit desired
// owner-execute bit. It does not group writes into a transaction.
// Replacement uses the host's rename semantics; Windows does not guarantee atomicity.
func (w *Workspace) ReplaceFile(name string, expected, desired Snapshot, mode os.FileMode) error {
	if !desired.Exists {
		return fmt.Errorf("publish %s: desired file must exist", name)
	}

	if err := w.Check(name, expected); err != nil {
		return err
	}

	if expected.Exists {
		info, err := w.root.Stat(name)
		if err != nil {
			return fmt.Errorf("read permissions for %s: %w", name, err)
		}

		mode = info.Mode() & permissionBits
	}

	if desired.Executable != nil {
		mode &^= 0100

		if *desired.Executable {
			mode |= 0100
		}
	}

	if err := w.root.MkdirAll(path.Dir(name), 0700); err != nil {
		return fmt.Errorf("create parent of %s: %w", name, err)
	}

	if strings.HasPrefix(name, stateDirectory+"/") {
		if err := w.ignoreState(); err != nil {
			return err
		}
	}

	temporaryName := path.Join(path.Dir(name), ".openlune-"+rand.Text()+".tmp")
	file, err := w.root.OpenFile(temporaryName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm())
	if err != nil {
		return fmt.Errorf("create temporary file for %s: %w", name, err)
	}
	defer w.root.Remove(temporaryName)
	defer file.Close()

	if _, err := file.Write(desired.Content); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}

	if err := file.Chmod(mode); err != nil {
		return fmt.Errorf("set permissions for %s: %w", name, err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("close %s: %w", name, err)
	}

	if err := w.Check(name, expected); err != nil {
		return err
	}

	if expected.Exists {
		err = w.root.Rename(temporaryName, name)
	} else {
		err = w.root.Link(temporaryName, name)
	}
	if err != nil {
		return fmt.Errorf("publish %s: %w", name, err)
	}

	return nil
}

// ignoreState keeps the checkout's own records out of Git from within their
// directory, so no repository has to ignore it. An existing file is the
// contributor's and stays as it is.
func (w *Workspace) ignoreState() error {
	name := stateDirectory + "/.gitignore"

	file, err := w.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("create %s: %w", name, err)
	}

	if _, err := file.WriteString("*\n"); err != nil {
		file.Close()

		return fmt.Errorf("write %s: %w", name, err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("close %s: %w", name, err)
	}

	return nil
}

// RemoveFile deletes a file after checking its observed contents and optional
// owner-execute bit. It leaves parent directories. The check and removal are
// separate operations, like ReplaceFile's.
func (w *Workspace) RemoveFile(name string, expected Snapshot) error {
	if !expected.Exists {
		return fmt.Errorf("remove %s: expected file must exist", name)
	}

	if err := w.Check(name, expected); err != nil {
		return err
	}

	if err := w.root.Remove(name); err != nil {
		return fmt.Errorf("remove %s: %w", name, err)
	}

	return nil
}

// RemoveEmptyDirectory removes a directory only if it has no entries and
// reports whether it did. A directory holding anything is never OpenLune's.
func (w *Workspace) RemoveEmptyDirectory(name string) bool {
	if err := w.check(name); err != nil {
		return false
	}

	info, err := w.root.Lstat(name)
	if err != nil || !info.IsDir() {
		return false
	}

	return w.root.Remove(name) == nil
}

// Restore undoes a publication while its bytes and tracked owner-execute bit match.
// Existing files regain their previous contents and any tracked owner-execute
// bit. They keep other current permissions. New files are removed.
// It leaves parent directories and rejects detected edits or unsafe paths.
// Checks and replacement or removal are separate operations, so concurrent
// changes after the checks can still be lost. Callers must run one apply at a time.
func (w *Workspace) Restore(name string, published, previous Snapshot, mode os.FileMode) error {
	if !published.Exists {
		return fmt.Errorf("restore %s: published file must exist", name)
	}

	if previous.Exists {
		return w.ReplaceFile(name, published, previous, mode)
	}

	return w.RemoveFile(name, published)
}

// DecodeJSON rejects unknown fields and trailing values in local metadata.
func DecodeJSON(content []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return err
	}

	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return fmt.Errorf("trailing JSON value")
	}

	return nil
}
