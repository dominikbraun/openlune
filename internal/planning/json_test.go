package planning_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

func compilation() adapter.Compilation {
	return adapter.Compilation{
		Identity: adapter.Identity{Client: client.ClaudeCode},
		Entries: []artifact.JSONEntry{
			{
				Resource: spec.Resource{
					Kind: spec.MCPKind,
					ID:   "first",
				},
				Path:    ".mcp.json",
				Object:  "mcpServers",
				Key:     "first",
				Content: []byte(`{"command":"/first","args":["one"]}`),
			},
			{
				Resource: spec.Resource{
					Kind: spec.MCPKind,
					ID:   "second",
				},
				Path:    ".mcp.json",
				Object:  "mcpServers",
				Key:     "second",
				Content: []byte(`{"command":"/second"}`),
			},
		},
	}
}

func TestJSONEntryOwnershipPreservesSiblingsAndRemovedEntries(t *testing.T) {
	compiled := compilation()
	before := state.Snapshot{
		Exists:  true,
		Content: []byte(`{"unrelated":{"number":9007199254740993},"mcpServers":{"user":{"args":[],"future":null}}}`),
	}
	initial, err := planning.Reconcile(compiled, planning.Ownership{
		Version: 1,
		Client:  client.ClaudeCode,
	}, map[string]state.Snapshot{".mcp.json": before})
	if err != nil || len(initial.Changes) != 1 || len(initial.NextOwnership.Records) != 2 {
		t.Fatalf("combined entry apply: %#v %v", initial, err)
	}

	after := initial.Changes[0].After
	if !strings.Contains(string(after.Content), "9007199254740993") || !strings.Contains(string(after.Content), `"future": null`) {
		t.Fatalf("lost unrelated data: %s", after.Content)
	}

	// Equivalent formatting and object-key order do not alter owned entries.
	var document map[string]json.RawMessage
	if err := json.Unmarshal(after.Content, &document); err != nil {
		t.Fatal(err)
	}

	after.Content, _ = json.Marshal(document)
	compiled.Entries = compiled.Entries[:1]
	repeat, err := planning.Reconcile(compiled, initial.NextOwnership, map[string]state.Snapshot{".mcp.json": after})
	if err != nil || len(repeat.Changes) != 0 || len(repeat.Retained) != 1 || repeat.Retained[0] != ".mcp.json#/mcpServers/second" || len(repeat.NextOwnership.Records) != 2 {
		t.Fatalf("retention or semantic hashing: %#v %v", repeat, err)
	}

	compiled.Entries[0].Content = []byte(`{"args":["changed"],"command":"/first"}`)
	updated, err := planning.Reconcile(compiled, initial.NextOwnership, map[string]state.Snapshot{".mcp.json": after})
	if err != nil || len(updated.Changes) != 1 || !strings.Contains(string(updated.Changes[0].After.Content), `"second"`) {
		t.Fatalf("entry update erased retained data: %#v %v", updated, err)
	}

	compiled.Entries[0].Resource.ID = "replacement"
	if _, err := planning.Reconcile(compiled, initial.NextOwnership, map[string]state.Snapshot{".mcp.json": after}); err == nil || !strings.Contains(err.Error(), "identity conflict") {
		t.Fatalf("changed identity took ownership: %v", err)
	}
}

func TestJSONRejectsCollisionsAmbiguityAndMalformedDocuments(t *testing.T) {
	for _, test := range []struct {
		content string
		want    string
	}{
		{
			content: `{"mcpServers":{"first":{"command":"/first","args":["one"]}}}`,
			want:    "unmanaged collision",
		},
		{
			content: `{"mcpServers":{},"mcpServers":{}}`,
			want:    "duplicate JSON member",
		},
		{
			content: `{"mcpServers":{"user":{"command":"a","command":"b"}}}`,
			want:    "duplicate JSON member",
		},
		{
			content: `{"mcpServers":null}`,
			want:    "must be an object",
		},
		{
			content: `[]`,
			want:    "must contain an object",
		},
		{
			content: `{} {}`,
			want:    "trailing JSON",
		},
	} {
		t.Run(test.content, func(t *testing.T) {
			_, err := planning.Reconcile(compilation(), planning.Ownership{}, map[string]state.Snapshot{".mcp.json": {
				Exists:  true,
				Content: []byte(test.content),
			}})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestJSONRejectsMissingOrEditedOwnedEntries(t *testing.T) {
	initial, err := planning.Reconcile(compilation(), planning.Ownership{}, map[string]state.Snapshot{".mcp.json": {}})
	if err != nil {
		t.Fatal(err)
	}

	for _, content := range []string{"", `{}`, `{"mcpServers":{"first":{"command":"edited"}}}`} {
		_, err := planning.Reconcile(adapter.Compilation{}, initial.NextOwnership, map[string]state.Snapshot{".mcp.json": {
			Exists:  content != "",
			Content: []byte(content),
		}})
		if err == nil || !strings.Contains(err.Error(), "missing or locally modified") {
			t.Fatalf("removed declarations bypassed drift: %v", err)
		}
	}
}
