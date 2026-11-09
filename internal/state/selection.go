package state

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/dominikbraun/openlune/internal/client"
)

const selectionName = "selection.json"

var errSelectionDirectoryAbsent = errors.New("selection directory is absent")

// FileSelectionStore stores only contributor choice, not ownership or approval.
// New directories/files use 0700/0600. Atomic replacement permits concurrent
// choices, with the last successful rename winning; it is not an apply lock.
type FileSelectionStore struct{}

var _ SelectionStore = FileSelectionStore{}

func (FileSelectionStore) LoadClient(ctx context.Context, repositoryRoot string) (client.ID, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	directory, err := selectionDirectory(repositoryRoot, false)

	if errors.Is(err, errSelectionDirectoryAbsent) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("load .openlune/%s: %w", selectionName, err)
	}
	defer directory.Close()

	content, err := readSelection(directory)

	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf("load .openlune/%s: %w", selectionName, err)
	}

	id, err := decodeSelection(content)

	if err != nil {
		return "", fmt.Errorf("load .openlune/%s: %w; select explicitly with --client to replace this choice", selectionName, err)
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	return id, nil
}

func (FileSelectionStore) SaveClient(ctx context.Context, repositoryRoot string, id client.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if !id.Valid() {
		return fmt.Errorf("save .openlune/%s: unknown client %q", selectionName, id)
	}

	directory, err := selectionDirectory(repositoryRoot, true)

	if err != nil {
		return fmt.Errorf("save .openlune/%s: %w", selectionName, err)
	}
	defer directory.Close()

	// Reading here checks for unsafe existing state but permits an explicit
	// choice to replace corrupt JSON. Missing or corrupt state never grants
	// ownership of any native configuration.
	previous, err := readSelection(directory)

	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("save .openlune/%s: %w", selectionName, err)
	}

	if previousID, err := decodeSelection(previous); err == nil && previousID == id {
		return nil
	}

	content, err := json.Marshal(struct {
		Version int       `json:"version"`
		Client  client.ID `json:"client"`
	}{
		Version: 1,
		Client:  id,
	})

	if err != nil {
		return fmt.Errorf("encode selection: %w", err)
	}

	temporaryName := ".selection-" + rand.Text() + ".tmp"
	file, err := directory.OpenFile(temporaryName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)

	if err != nil {
		return fmt.Errorf("create temporary selection: %w", err)
	}
	defer directory.Remove(temporaryName)
	defer file.Close()

	if _, err := file.Write(append(content, '\n')); err != nil {
		return fmt.Errorf("write temporary selection: %w", err)
	}

	if err := file.Sync(); err != nil {
		return fmt.Errorf("sync temporary selection: %w", err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("close temporary selection: %w", err)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	// Rename replaces the entry itself, never following a last-moment symlink.
	if info, err := directory.Lstat(selectionName); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("save .openlune/%s: destination must be a regular file, not a symlink or directory", selectionName)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect selection destination: %w", err)
	}

	if err := directory.Rename(temporaryName, selectionName); err != nil {
		return fmt.Errorf("publish .openlune/%s: %w", selectionName, err)
	}

	return nil
}

func selectionDirectory(repositoryRoot string, create bool) (*os.Root, error) {
	if repositoryRoot == "" {
		return nil, fmt.Errorf("RepositoryRoot is required")
	}

	repository, err := os.OpenRoot(repositoryRoot)

	if err != nil {
		return nil, fmt.Errorf("open repository %q: %w", repositoryRoot, err)
	}
	defer repository.Close()

	if create {
		if err := repository.Mkdir(".openlune", 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("create .openlune: %w", err)
		}
	}

	info, err := repository.Lstat(".openlune")

	if !create && errors.Is(err, os.ErrNotExist) {
		return nil, errSelectionDirectoryAbsent
	}

	if err != nil {
		return nil, err
	}

	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf(".openlune must be a directory, not a symlink")
	}

	directory, err := repository.OpenRoot(".openlune")

	if err != nil {
		return nil, err
	}

	opened, err := directory.Stat(".")

	if err != nil {
		directory.Close()

		return nil, fmt.Errorf("inspect opened .openlune directory: %w", err)
	}

	if !os.SameFile(info, opened) {
		directory.Close()

		return nil, fmt.Errorf(".openlune changed while opening selection state")
	}

	return directory, nil
}

func readSelection(directory *os.Root) ([]byte, error) {
	info, err := directory.Lstat(selectionName)

	if err != nil {
		return nil, err
	}

	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s must be a regular file, not a symlink or directory", selectionName)
	}

	file, err := directory.Open(selectionName)

	if err != nil {
		return nil, err
	}
	defer file.Close()

	opened, err := file.Stat()

	if err != nil {
		return nil, fmt.Errorf("inspect opened %s: %w", selectionName, err)
	}

	if !os.SameFile(info, opened) {
		return nil, fmt.Errorf("%s changed while opening", selectionName)
	}

	return io.ReadAll(file)
}

func decodeSelection(content []byte) (client.ID, error) {
	decoder := json.NewDecoder(bytes.NewReader(content))
	start, err := decoder.Token()

	if err != nil || start != json.Delim('{') {
		return "", fmt.Errorf("expected a selection JSON object")
	}

	fields := make(map[string]json.RawMessage)

	for decoder.More() {
		token, err := decoder.Token()

		if err != nil {
			return "", fmt.Errorf("decode selection field: %w", err)
		}

		key, ok := token.(string)

		if !ok || (key != "version" && key != "client") {
			return "", fmt.Errorf("unknown selection field %q", token)
		}

		if _, exists := fields[key]; exists {
			return "", fmt.Errorf("duplicate selection field %q", key)
		}

		var value json.RawMessage

		if err := decoder.Decode(&value); err != nil {
			return "", fmt.Errorf("decode selection.%s: %w", key, err)
		}

		fields[key] = value
	}

	if _, err := decoder.Token(); err != nil {
		return "", fmt.Errorf("close selection object: %w", err)
	}

	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("unexpected trailing selection JSON")
	}

	var version int

	if err := json.Unmarshal(fields["version"], &version); err != nil || version != 1 {
		return "", fmt.Errorf("selection.version must be integer 1")
	}

	var id client.ID

	if err := json.Unmarshal(fields["client"], &id); err != nil || !id.Valid() {
		return "", fmt.Errorf("selection.client must be copilot-cli or claude-code")
	}

	return id, nil
}
