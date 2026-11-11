package state

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dominikbraun/openlune/internal/client"
)

const selectionPath = ".openlune/selection.json"

type selection struct {
	Version int       `json:"version"`
	Client  client.ID `json:"client"`
}

// FileSelectionStore stores contributor choice, never ownership or approval.
// Explicit selection may replace malformed JSON; unsafe file paths still fail.
type FileSelectionStore struct{}

var _ SelectionStore = FileSelectionStore{}

func (FileSelectionStore) LoadClient(ctx context.Context, repositoryRoot string) (client.ID, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	workspace, err := OpenWorkspace(repositoryRoot)
	if err != nil {
		return "", err
	}
	defer workspace.Close()

	snapshot, err := workspace.Read(selectionPath)
	if err != nil {
		return "", fmt.Errorf("load %s: %w", selectionPath, err)
	}

	if !snapshot.Exists {
		return "", nil
	}

	id, err := decodeSelection(snapshot.Content)
	if err != nil {
		return "", fmt.Errorf("load %s: %w; select explicitly with --client to replace this choice", selectionPath, err)
	}

	return id, nil
}

func (FileSelectionStore) SaveClient(ctx context.Context, repositoryRoot string, id client.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if !id.Valid() {
		return fmt.Errorf("save %s: unknown client %q", selectionPath, id)
	}

	workspace, err := OpenWorkspace(repositoryRoot)
	if err != nil {
		return err
	}
	defer workspace.Close()

	previous, err := workspace.Read(selectionPath)
	if err != nil {
		return fmt.Errorf("save %s: %w", selectionPath, err)
	}

	if previousID, err := decodeSelection(previous.Content); err == nil && previousID == id {
		return nil
	}

	content, err := json.Marshal(selection{
		Version: 1,
		Client:  id,
	})
	if err != nil {
		return fmt.Errorf("encode selection: %w", err)
	}

	return workspace.Replace(selectionPath, previous, append(content, '\n'), 0600)
}

func decodeSelection(content []byte) (client.ID, error) {
	var saved selection

	if err := DecodeJSON(content, &saved); err != nil {
		return "", err
	}

	if saved.Version != 1 || !saved.Client.Valid() {
		return "", fmt.Errorf("expected selection version 1 and a known client")
	}

	return saved.Client, nil
}
