package planning_test

import (
	"crypto/sha256"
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

type jsoncDocumentPath string

func (path jsoncDocumentPath) AllowsJSONC(name string) bool {
	return name == string(path)
}

func TestJSONCSyntaxUsesPassedAdapterCapability(t *testing.T) {
	const path = "custom/settings.json"
	for _, test := range []struct {
		name    string
		jsonc   adapter.JSONCAdapter
		accepts bool
	}{
		{name: "absent"},
		{
			name:  "different path",
			jsonc: jsoncDocumentPath("different/settings.json"),
		},
		{
			name:    "native path",
			jsonc:   jsoncDocumentPath(path),
			accepts: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			compiled := compilation()
			compiled.Client = client.Copilot
			for index := range compiled.Entries {
				compiled.Entries[index].Path = path
			}

			result, err := planning.Reconcile(compiled, planning.Ownership{}, map[string]state.Snapshot{path: {
				Exists:  true,
				Content: []byte("{/* native comment */\"mcpServers\": {},}"),
			}}, nil, test.jsonc)
			if (err == nil) != test.accepts {
				t.Fatalf("JSONC acceptance = %v, want %v: %v", err == nil, test.accepts, err)
			}

			if test.accepts && len(result.Changes) != 1 {
				t.Fatalf("accepted native settings were not reconciled: %#v", result.Changes)
			}
		})
	}
}

func TestJSONEntriesShareClaimsAndPreserveOtherClientsEntries(t *testing.T) {
	first := compilation()
	initial, err := planning.Reconcile(first, planning.Ownership{}, map[string]state.Snapshot{".mcp.json": {}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	second := compilation()
	second.Client = client.Copilot
	second.Entries = second.Entries[:1]
	second.Entries[0].Resource.ID = "copilot-first"
	observed := map[string]state.Snapshot{".mcp.json": initial.Changes[0].After}
	if _, err := planning.Reconcile(second, initial.NextOwnership, observed, nil, nil); err == nil {
		t.Fatal("sharing proceeded without checking the other client's requirement")
	}

	identity := ".mcp.json#/mcpServers/first"
	agreements := map[string]planning.OutputRequirements{identity: {SHA256: initial.NextOwnership.Records[0].SHA256}}
	shared, err := planning.Reconcile(second, initial.NextOwnership, observed, agreements, nil)
	if err != nil || len(shared.Changes) != 0 || len(shared.NextOwnership.Records) != 2 || len(shared.NextOwnership.Records[0].Claims) != 2 {
		t.Fatalf("add a shared entry claim: %#v, %v", shared, err)
	}

	if len(initial.NextOwnership.Records[0].Claims) != 1 {
		t.Fatal("reconciliation mutated the previous ownership")
	}

	// The second entry belongs only to Claude. Preserve its private local edit
	// while Copilot updates the shared entry after both clients agreed.
	var document map[string]any
	if err := json.Unmarshal(observed[".mcp.json"].Content, &document); err != nil {
		t.Fatal(err)
	}

	document["mcpServers"].(map[string]any)["second"] = map[string]any{"command": "private-local-edit"}
	content, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}

	observed[".mcp.json"] = state.Snapshot{
		Exists:  true,
		Content: content,
	}
	second.Entries[0].Content = []byte(`{"command":"/updated"}`)
	agreements[identity] = planning.OutputRequirements{SHA256: sha256.Sum256(second.Entries[0].Content)}
	updated, err := planning.Reconcile(second, shared.NextOwnership, observed, agreements, nil)
	if err != nil || len(updated.Changes) != 1 || !strings.Contains(string(updated.Changes[0].After.Content), "private-local-edit") {
		t.Fatalf("shared entry update overwrote private data: %#v, %v", updated, err)
	}

	if len(updated.NextOwnership.Records[0].Claims) != 2 || len(updated.NextOwnership.Records[1].Claims) != 1 {
		t.Fatal("entry claims were lost or broadened")
	}
}

func compilation() adapter.Compilation {
	return adapter.Compilation{
		Client: client.ClaudeCode,
		Entries: []artifact.Entry{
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
		Version: 2,
		Clients: map[client.ID]planning.AppliedClient{},
	}, map[string]state.Snapshot{".mcp.json": before}, nil, nil)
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
	repeat, err := planning.Reconcile(compiled, initial.NextOwnership, map[string]state.Snapshot{".mcp.json": after}, nil, nil)
	if err != nil || len(repeat.Changes) != 1 || len(repeat.Removed) != 1 || repeat.Removed[0].NativeName != "second" || len(repeat.NextOwnership.Records) != 1 {
		t.Fatalf("undeclared entry removal or semantic hashing: %#v %v", repeat, err)
	}

	compiled.Entries[0].Content = []byte(`{"args":["changed"],"command":"/first"}`)
	updated, err := planning.Reconcile(compiled, initial.NextOwnership, map[string]state.Snapshot{".mcp.json": after}, nil, nil)
	if err != nil || len(updated.Changes) != 1 || strings.Contains(string(updated.Changes[0].After.Content), `"second"`) || !strings.Contains(string(updated.Changes[0].After.Content), `"user"`) {
		t.Fatalf("entry update kept the undeclared entry or erased unrelated data: %#v %v", updated, err)
	}

	// A renamed resource that renders the same entry takes over its claim.
	compiled.Entries[0].Resource.ID = "replacement"
	renamed, err := planning.Reconcile(compiled, initial.NextOwnership, map[string]state.Snapshot{".mcp.json": after}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	if records := renamed.NextOwnership.Records; len(records) != 1 || records[0].Key != "first" || records[0].Claims[client.ClaudeCode] != compiled.Entries[0].Resource {
		t.Fatalf("renamed entry claim: %#v", records)
	}
}

func TestOutputsRenderedTwiceAreRejected(t *testing.T) {
	ownership := planning.Ownership{
		Version: 2,
		Clients: map[client.ID]planning.AppliedClient{},
	}

	entries := compilation()
	entries.Entries[1].Key = entries.Entries[0].Key
	if _, err := planning.Reconcile(entries, ownership, map[string]state.Snapshot{".mcp.json": {}}, nil, nil); err == nil || !strings.Contains(err.Error(), "duplicate JSON output .mcp.json#/mcpServers/first") {
		t.Fatalf("entry rendered by two resources: %v", err)
	}

	file := func(id string) artifact.File {
		return artifact.File{
			Resource: spec.Resource{
				Kind: spec.InstructionsKind,
				ID:   id,
			},
			Path:    "CLAUDE.md",
			Content: []byte(id),
		}
	}
	files := adapter.Compilation{
		Client: client.ClaudeCode,
		Files:  []artifact.File{file("project"), file("main")},
	}
	if _, err := planning.Reconcile(files, ownership, map[string]state.Snapshot{"CLAUDE.md": {}}, nil, nil); err == nil || !strings.Contains(err.Error(), "duplicate output CLAUDE.md") {
		t.Fatalf("file rendered by two resources: %v", err)
	}
}

func TestJSONRejectsCollisionsAmbiguityAndMalformedDocuments(t *testing.T) {
	for _, test := range []struct {
		content string
		want    string
	}{
		{
			content: `{"mcpServers":{"first":{"command":"/first","args":["one"]}}}`,
			want:    "OpenLune did not write it",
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
			}}, nil, nil)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestJSONRejectsMissingOrEditedOwnedEntries(t *testing.T) {
	initial, err := planning.Reconcile(compilation(), planning.Ownership{}, map[string]state.Snapshot{".mcp.json": {}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, content := range []string{"", `{}`, `{"mcpServers":{"first":{"command":"edited"}}}`} {
		_, err := planning.Reconcile(compilation(), initial.NextOwnership, map[string]state.Snapshot{".mcp.json": {
			Exists:  content != "",
			Content: []byte(content),
		}}, nil, nil)
		if err == nil || !strings.Contains(err.Error(), "changed or deleted after OpenLune wrote it") {
			t.Fatalf("missing or edited entry bypassed drift: %v", err)
		}
	}
}
