package planning_test

import (
	"bytes"
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"

	"github.com/pelletier/go-toml/v2"
)

const codexConfigPath = ".codex/config.toml"

func tomlCompilation(content string) adapter.Compilation {
	return adapter.Compilation{
		Client: client.Codex,
		Entries: []artifact.Entry{
			{
				Resource: spec.Resource{
					Kind: spec.MCPKind,
					ID:   "probe",
				},
				Path:    codexConfigPath,
				Format:  "toml",
				Object:  "mcp_servers",
				Key:     "probe",
				Content: []byte(content),
			},
		},
	}
}

func TestTOMLMergingPreservesNativeConfigurationAndUnchangedReapply(t *testing.T) {
	prefix := "# Contributor settings\r\nmodel = 'custom/model' # keep quotes\r\nlarge = 9_007_199_254_740_993\r\ncreated = 2026-11-16T10:30:00Z\r\npattern = '''${TOKEN} {{literal}}'''\r\n"
	suffix := "\r\n[mcp_servers.unrelated]\r\ncommand = 'keep'\r\nargs = []\r\n\r\n[projects.'local path']\r\ntrust_level = 'trusted' # keep trust\r\n"
	before := state.Snapshot{
		Exists:  true,
		Content: []byte(prefix + suffix),
	}
	compilation := tomlCompilation(`{"command":"/stable path/openlune","args":["mcp","run","${literal}"],"enabled_tools":[]}`)
	initial, err := planning.Reconcile(compilation, planning.Ownership{}, map[string]state.Snapshot{codexConfigPath: before}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(initial.Changes) != 1 || initial.NextOwnership.Records[0].Format != "toml" {
		t.Fatalf("TOML output not owned independently: %#v", initial)
	}

	after := initial.Changes[0].After
	if !bytes.Contains(after.Content, before.Content) {
		t.Fatalf("unrelated literal configuration changed: %s", after.Content)
	}

	repeated, err := planning.Reconcile(compilation, initial.NextOwnership, map[string]state.Snapshot{codexConfigPath: after}, nil, nil)
	if err != nil || len(repeated.Changes) != 0 {
		t.Fatalf("unchanged TOML reapply writes: %#v %v", repeated.Changes, err)
	}

	compilation.Entries[0].Content = []byte(`{"url":"https://example.invalid/mcp?q=${literal}","enabled_tools":["lookup"]}`)
	updated, err := planning.Reconcile(compilation, initial.NextOwnership, map[string]state.Snapshot{codexConfigPath: after}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	native := updated.Changes[0].After.Content
	if !bytes.Contains(native, []byte(prefix)) || !bytes.Contains(native, []byte(suffix)) {
		t.Fatalf("entry update changed native configuration: %s", native)
	}

	entry := readTOMLProbe(t, native)
	if entry["url"] != "https://example.invalid/mcp?q=${literal}" || entry["command"] != nil || entry["args"] != nil {
		t.Fatalf("transport update retained obsolete launch settings: %#v", entry)
	}
}

func TestTOMLNestedTablesStayInsideTheOwnedEntry(t *testing.T) {
	compilation := tomlCompilation(`{"url":"https://example.invalid/mcp","http_headers":{"X-Workspace":"acme","odd name":"kept"},"env_http_headers":{"X-Api-Key":"TRACKER_KEY"}}`)
	before := state.Snapshot{
		Exists:  true,
		Content: []byte("model = 'custom'\n\n[mcp_servers.unrelated]\ncommand = 'keep'\n"),
	}
	initial, err := planning.Reconcile(compilation, planning.Ownership{}, map[string]state.Snapshot{codexConfigPath: before}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	after := initial.Changes[0].After
	var document map[string]any
	if err := toml.Unmarshal(after.Content, &document); err != nil {
		t.Fatal(err)
	}

	entry := readTOMLProbe(t, after.Content)
	static, _ := entry["http_headers"].(map[string]any)
	sourced, _ := entry["env_http_headers"].(map[string]any)

	if len(document) != 2 || static["X-Workspace"] != "acme" || static["odd name"] != "kept" || sourced["X-Api-Key"] != "TRACKER_KEY" {
		t.Fatalf("nested tables left the entry: %s", after.Content)
	}

	repeated, err := planning.Reconcile(compilation, initial.NextOwnership, map[string]state.Snapshot{codexConfigPath: after}, nil, nil)
	if err != nil || len(repeated.Changes) != 0 {
		t.Fatalf("unchanged nested entry reapply writes: %#v %v", repeated.Changes, err)
	}

	compilation.Entries[0].Content = []byte(`{"url":"https://example.invalid/mcp","http_headers":{"X-Workspace":"other"}}`)
	updated, err := planning.Reconcile(compilation, initial.NextOwnership, map[string]state.Snapshot{codexConfigPath: after}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	entry = readTOMLProbe(t, updated.Changes[0].After.Content)
	if static, _ := entry["http_headers"].(map[string]any); static["X-Workspace"] != "other" || len(static) != 1 || entry["env_http_headers"] != nil {
		t.Fatalf("nested update retained obsolete headers: %s", updated.Changes[0].After.Content)
	}
}

func TestTOMLValidNativeLayoutsCanUpdateOwnedEntry(t *testing.T) {
	compilation := tomlCompilation(`{"args":[],"command":"old"}`)
	initial, err := planning.Reconcile(compilation, planning.Ownership{}, map[string]state.Snapshot{codexConfigPath: {}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, layout := range []string{
		"[mcp_servers.probe]\ncommand='old'\nargs=[]\n[mcp_servers.other]\ncommand='keep'\n",
		"[mcp_servers]\nprobe.command='old'\nprobe.args=[]\nother.command='keep'\n",
		"mcp_servers.probe.command='old'\nmcp_servers.probe.args=[]\nmcp_servers.other.command='keep'\n",
		"mcp_servers={probe={command='old',args=[]},other={command='keep'}}\n",
		"mcp_servers = { probe.command = 'old', probe.args = [], other.command = 'keep' }\n",
		"mcp_servers = {\nprobe={command='old',args=[]},\nother={command='keep'},\n}\n",
		"[mcp_servers]\nprobe={command='old',args=[]}\nother={command='keep'}\n",
		"['mcp_servers'.'probe'] # quoted table\ncommand='old' # local formatting\nargs=[]\n['mcp_servers'.'other']\ncommand='keep'\n",
	} {
		t.Run(layout, func(t *testing.T) {
			observed := map[string]state.Snapshot{codexConfigPath: {
				Exists:  true,
				Content: []byte("# user comment\nmodel='custom'\n" + layout),
			}}
			unchanged, err := planning.Reconcile(compilation, initial.NextOwnership, observed, nil, nil)
			if err != nil || len(unchanged.Changes) != 0 {
				t.Fatalf("equivalent valid layout rejected: %v", err)
			}

			updatedCompilation := tomlCompilation(`{"url":"https://example.invalid/updated","enabled_tools":[]}`)
			updated, err := planning.Reconcile(updatedCompilation, initial.NextOwnership, observed, nil, nil)
			if err != nil {
				t.Fatal(err)
			}

			content := updated.Changes[0].After.Content
			if !bytes.HasPrefix(content, []byte("# user comment\nmodel='custom'\n")) {
				t.Fatalf("unrelated prefix normalized: %s", content)
			}

			entry := readTOMLProbe(t, content)
			if entry["url"] != "https://example.invalid/updated" || entry["command"] != nil || entry["args"] != nil || len(entry["enabled_tools"].([]any)) != 0 {
				t.Fatalf("native entry update lost intent: %#v", entry)
			}

			var document map[string]any
			if err := toml.Unmarshal(content, &document); err != nil {
				t.Fatal(err)
			}
			if document["mcp_servers"].(map[string]any)["other"].(map[string]any)["command"] != "keep" {
				t.Fatalf("unrelated inline/dotted server changed: %s", content)
			}
		})
	}
}

func TestTOMLRewrittenEntryLeavesNoLinesBehind(t *testing.T) {
	owned, err := planning.Reconcile(tomlCompilation(`{"command":"/bin/cat","args":["0"]}`), planning.Ownership{}, map[string]state.Snapshot{codexConfigPath: {}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	if len(owned.Changes) != 1 {
		t.Fatalf("want one change creating the document, got %d", len(owned.Changes))
	}

	if created := owned.Changes[0].After.Content; bytes.HasPrefix(created, []byte("\n")) {
		t.Fatalf("created document starts with a blank line: %q", created)
	}

	for _, test := range []struct {
		before string
		rest   string
	}{
		{
			before: "[mcp_servers.probe]\ncommand = '/bin/cat'\nargs = ['0']\n",
			rest:   "",
		},
		{
			// The blank line before the entry keeps its neighbours apart.
			before: "model = 'm'\n\n[mcp_servers.probe]\ncommand = '/bin/cat'\nargs = ['0']\n[mcp_servers.other]\ncommand = 'keep'\n",
			rest:   "model = 'm'\n\n[mcp_servers.other]\ncommand = 'keep'\n",
		},
		{
			before: "model = 'm' # keep\n\n[mcp_servers.other]\ncommand = 'keep'\n\n[mcp_servers.probe]\ncommand = '/bin/cat'\nargs = ['0']\n",
			rest:   "model = 'm' # keep\n\n[mcp_servers.other]\ncommand = 'keep'\n",
		},
		{
			before: "model = 'm'\n\n[mcp_servers.probe]\ncommand = '/bin/cat' # local note\nargs = ['0']\n\n# about other\n[mcp_servers.other]\ncommand = 'keep'\n",
			rest:   "model = 'm'\n\n# about other\n[mcp_servers.other]\ncommand = 'keep'\n",
		},
		{
			before: "[mcp_servers]\nprobe.command = '/bin/cat'\nprobe.args = ['0']\nother.command = 'keep'\n",
			rest:   "[mcp_servers]\nother.command = 'keep'\n",
		},
	} {
		ownership := owned.NextOwnership
		content := test.before

		// Every rewrite must read like the first write into the rest of the
		// document, however often the entry was rewritten before.
		for _, argument := range []string{"1", "2", "3"} {
			compilation := tomlCompilation(`{"command":"/bin/cat","args":["` + argument + `"]}`)
			fresh, err := planning.Reconcile(compilation, planning.Ownership{}, map[string]state.Snapshot{codexConfigPath: {
				Exists:  true,
				Content: []byte(test.rest),
			}}, nil, nil)
			if err != nil {
				t.Fatal(err)
			}

			rewritten, err := planning.Reconcile(compilation, ownership, map[string]state.Snapshot{codexConfigPath: {
				Exists:  true,
				Content: []byte(content),
			}}, nil, nil)
			if err != nil {
				t.Fatalf("%q: %v", content, err)
			}

			if len(fresh.Changes) != 1 || len(rewritten.Changes) != 1 {
				t.Fatalf("%q: want one change each, got %d and %d", content, len(fresh.Changes), len(rewritten.Changes))
			}

			want := string(fresh.Changes[0].After.Content)
			if got := string(rewritten.Changes[0].After.Content); got != want {
				t.Fatalf("rewrote %q into %q, want %q", content, got, want)
			}

			ownership = rewritten.NextOwnership
			content = want
		}
	}
}

func TestTOMLAddingEntryToExistingInlineContainer(t *testing.T) {
	for _, native := range []string{
		"mcp_servers = {}\n",
		"mcp_servers = {other={command='keep'}}\n",
		"mcp_servers = {\nother.command='keep',\n}\n",
		"[mcp_servers]\nother={command='keep'}\n",
	} {
		initial, err := planning.Reconcile(tomlCompilation(`{"url":"https://example.invalid/mcp"}`), planning.Ownership{}, map[string]state.Snapshot{codexConfigPath: {
			Exists:  true,
			Content: []byte(native),
		}}, nil, nil)
		if err != nil {
			t.Fatalf("valid inline container rejected: %s: %v", native, err)
		}

		if readTOMLProbe(t, initial.Changes[0].After.Content)["url"] != "https://example.invalid/mcp" {
			t.Fatal("new inline entry missing")
		}
	}
}

func TestTOMLOwnershipProtectsEditsAndCollisions(t *testing.T) {
	compilation := tomlCompilation(`{"url":"https://example.invalid/mcp"}`)
	initial, err := planning.Reconcile(compilation, planning.Ownership{}, map[string]state.Snapshot{codexConfigPath: {}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, content := range []string{"", "[mcp_servers]\n", "[mcp_servers.probe]\nurl='https://local-edit.invalid'\n"} {
		observed := map[string]state.Snapshot{codexConfigPath: {
			Exists:  content != "",
			Content: []byte(content),
		}}

		if _, err := planning.Reconcile(compilation, initial.NextOwnership, observed, nil, nil); err == nil || !strings.Contains(err.Error(), "TOML entry") || !strings.Contains(err.Error(), "changed or deleted after OpenLune wrote it") {
			t.Fatalf("missing or edited entry accepted or wrong context: %v", err)
		}

		// Undeclared, an edited entry still stops planning; one that is
		// already gone only releases its ownership.
		released, err := planning.Reconcile(adapter.Compilation{Client: compilation.Client}, initial.NextOwnership, observed, nil, nil)
		if strings.Contains(content, "probe") {
			if err == nil || !strings.Contains(err.Error(), "changed or deleted after OpenLune wrote it") {
				t.Fatalf("undeclared local edit accepted: %v", err)
			}
		} else if err != nil || len(released.Changes) != 0 || len(released.NextOwnership.Records) != 0 {
			t.Fatalf("absent undeclared entry was not released: %#v %v", released, err)
		}
	}

	for _, content := range []string{
		"[mcp_servers.probe]\nurl='https://example.invalid/mcp'\n",
		"mcp_servers = 'not a table'\n",
		"[mcp_servers]\nprobe={url='one',url='two'}\n",
		"[mcp_servers.probe]\nurl='one'\n[mcp_servers.probe]\nurl='two'\n",
	} {
		_, err := planning.Reconcile(compilation, planning.Ownership{}, map[string]state.Snapshot{codexConfigPath: {
			Exists:  true,
			Content: []byte(content),
		}}, nil, nil)
		if err == nil || !strings.Contains(err.Error(), codexConfigPath) {
			t.Fatalf("collision/malformed document accepted: %q %v", content, err)
		}
	}
}

func TestTOMLSharedClaimsRequireAgreement(t *testing.T) {
	compilation := tomlCompilation(`{"url":"https://example.invalid/mcp"}`)
	initial, err := planning.Reconcile(compilation, planning.Ownership{}, map[string]state.Snapshot{codexConfigPath: {}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	other := tomlCompilation(`{"url":"https://example.invalid/mcp"}`)
	other.Client = client.Cursor
	observed := map[string]state.Snapshot{codexConfigPath: initial.Changes[0].After}
	if _, err := planning.Reconcile(other, initial.NextOwnership, observed, nil, nil); err == nil || !strings.Contains(err.Error(), "shared output conflict") {
		t.Fatalf("shared claim accepted without agreement: %v", err)
	}

	identity := codexConfigPath + "#/mcp_servers/probe"
	agreements := map[string]planning.OutputRequirements{identity: {SHA256: initial.NextOwnership.Records[0].SHA256}}
	shared, err := planning.Reconcile(other, initial.NextOwnership, observed, agreements, nil)
	if err != nil || len(shared.Changes) != 0 || len(shared.NextOwnership.Records[0].Claims) != 2 {
		t.Fatalf("TOML shared claim failed: %#v %v", shared, err)
	}

	other.Entries[0].Content = []byte(`{"url":"https://example.invalid/updated"}`)
	if _, err := planning.Reconcile(other, shared.NextOwnership, observed, agreements, nil); err == nil {
		t.Fatal("conflicting shared update accepted")
	}

	agreements[identity] = planning.OutputRequirements{SHA256: sha256.Sum256(other.Entries[0].Content)}
	if updated, err := planning.Reconcile(other, shared.NextOwnership, observed, agreements, nil); err != nil || len(updated.Changes) != 1 {
		t.Fatalf("agreed TOML update failed: %#v %v", updated, err)
	}
}

func readTOMLProbe(t *testing.T, content []byte) map[string]any {
	t.Helper()
	var document map[string]any
	if err := toml.Unmarshal(content, &document); err != nil {
		t.Fatalf("invalid native TOML: %v\n%s", err, content)
	}

	return document["mcp_servers"].(map[string]any)["probe"].(map[string]any)
}
