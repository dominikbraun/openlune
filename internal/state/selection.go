package state

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/dominikbraun/openlune/internal/client"
)

const selectionPath = ".openlune/selection.json"

type selection struct {
	Version      int       `json:"version"`
	Client       client.ID `json:"client"`
	ManifestPath string    `json:"manifest,omitempty"`
}

// FileSelectionStore stores contributor choice, never ownership or approval.
// Explicit selection may replace malformed JSON; unsafe file paths still fail.
type FileSelectionStore struct{}

var _ SelectionStore = FileSelectionStore{}

func (FileSelectionStore) LoadSelection(ctx context.Context, repositoryRoot string) (Selection, error) {
	if err := ctx.Err(); err != nil {
		return Selection{}, err
	}

	workspace, err := OpenWorkspace(repositoryRoot)
	if err != nil {
		return Selection{}, err
	}
	defer workspace.Close()

	snapshot, err := workspace.Read(selectionPath)
	if err != nil {
		return Selection{}, fmt.Errorf("load %s: %w", selectionPath, err)
	}

	if !snapshot.Exists {
		return Selection{}, nil
	}

	chosen, err := decodeSelection(snapshot.Content)
	if err != nil {
		return Selection{}, fmt.Errorf("load %s: %w; select explicitly with --client and optionally --manifest to replace this choice", selectionPath, err)
	}

	return chosen, nil
}

func (FileSelectionStore) SaveSelection(ctx context.Context, repositoryRoot string, chosen Selection) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if !chosen.Client.Valid() || !validManifestChoice(chosen.ManifestPath) {
		return fmt.Errorf("save %s: expected a known client and a nonempty UTF-8 manifest path without NUL", selectionPath)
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

	if previousChoice, err := decodeSelection(previous.Content); err == nil && previousChoice == chosen {
		return nil
	}

	content, err := json.Marshal(selection{
		Version:      2,
		Client:       chosen.Client,
		ManifestPath: chosen.ManifestPath,
	})
	if err != nil {
		return fmt.Errorf("encode selection: %w", err)
	}

	return workspace.Replace(selectionPath, previous, append(content, '\n'), 0600)
}

func decodeSelection(content []byte) (Selection, error) {
	var saved selection

	if err := DecodeJSON(content, &saved); err != nil {
		return Selection{}, err
	}

	if !saved.Client.Valid() || saved.Version != 1 && saved.Version != 2 {
		return Selection{}, fmt.Errorf("expected selection version 1 or 2 and a known client")
	}

	if saved.Version == 1 && saved.ManifestPath != "" || saved.Version == 2 && !validManifestChoice(saved.ManifestPath) {
		return Selection{}, fmt.Errorf("invalid manifest choice for selection version %d", saved.Version)
	}

	return Selection{
		Client:       saved.Client,
		ManifestPath: saved.ManifestPath,
	}, nil
}

func validManifestChoice(name string) bool {
	return name != "" && utf8.ValidString(name) && !strings.ContainsRune(name, 0)
}
