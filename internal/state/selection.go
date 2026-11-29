package state

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/dominikbraun/openlune/internal/client"
)

const selectionPath = ".openlune/selection.json"

type selection struct {
	Version int       `json:"version"`
	Client  client.ID `json:"client"`
	// Manifest was once remembered here. It is accepted so such files still
	// load, but never read or written.
	Manifest json.RawMessage `json:"manifest,omitempty"`
}

// FileSelectionStore stores contributor choice, never ownership or approval.
// Explicit selection may replace malformed JSON; unsafe file paths still fail.
type FileSelectionStore struct{}

var _ SelectionStore = FileSelectionStore{}

func (FileSelectionStore) LoadSelection(ctx context.Context, repositoryRoot string) (client.ID, error) {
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

	chosen, err := decodeSelection(snapshot.Content)
	if err != nil {
		return "", fmt.Errorf("decode %s: %w", selectionPath, err)
	}

	return chosen, nil
}

func (FileSelectionStore) SaveSelection(ctx context.Context, repositoryRoot string, chosen client.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if !chosen.Valid() {
		return fmt.Errorf("save %s: unknown client %q", selectionPath, chosen)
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

	content, err := json.Marshal(selection{
		Version: 2,
		Client:  chosen,
	})
	if err != nil {
		return fmt.Errorf("encode selection: %w", err)
	}

	content = append(content, '\n')

	// Comparing the encoded file rather than the decoded choice also drops
	// a manifest entry left by an earlier version on the next save.
	if bytes.Equal(previous.Content, content) {
		return nil
	}

	return workspace.Replace(selectionPath, previous, content, 0600)
}

func decodeSelection(content []byte) (client.ID, error) {
	var saved selection

	if err := DecodeJSON(content, &saved); err != nil {
		return "", err
	}

	if !saved.Client.Valid() || saved.Version != 2 {
		return "", fmt.Errorf("expected selection version 2 and a known client")
	}

	return saved.Client, nil
}
