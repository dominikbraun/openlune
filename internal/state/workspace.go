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

// Snapshot observes existence and content. Permissions are preserved by the
// writer but are not configuration inputs or ownership metadata.
type Snapshot struct {
	Exists  bool
	Content []byte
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
		if component == ".." || component == "" {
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

	return Snapshot{
		Exists:  true,
		Content: content,
	}, nil
}

func EqualSnapshot(left, right Snapshot) bool {
	return left.Exists == right.Exists && bytes.Equal(left.Content, right.Content)
}

func (w *Workspace) Check(name string, expected Snapshot) error {
	actual, err := w.Read(name)
	if err != nil {
		return err
	}

	if !EqualSnapshot(actual, expected) {
		return fmt.Errorf("%s changed since review; replan", name)
	}

	return nil
}

// Replace checks the observed contents, then publishes one complete file
// atomically. Mode applies to new files; existing files keep their permissions.
// Creating a file fails if the destination exists. Updates use rename, so an
// editor can still change the file between the final check and replacement.
// Replace does not delete files, roll back writes or group files into a transaction.
func (w *Workspace) Replace(name string, expected Snapshot, content []byte, mode os.FileMode) error {
	if err := w.Check(name, expected); err != nil {
		return err
	}

	if expected.Exists {
		info, err := w.root.Stat(name)
		if err != nil {
			return fmt.Errorf("read permissions for %s: %w", name, err)
		}

		mode = info.Mode().Perm()
	}

	if err := w.root.MkdirAll(path.Dir(name), 0700); err != nil {
		return fmt.Errorf("create parent of %s: %w", name, err)
	}

	temporaryName := path.Join(path.Dir(name), ".openlune-"+rand.Text()+".tmp")
	file, err := w.root.OpenFile(temporaryName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return fmt.Errorf("create temporary file for %s: %w", name, err)
	}
	defer w.root.Remove(temporaryName)
	defer file.Close()

	if _, err := file.Write(content); err != nil {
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
