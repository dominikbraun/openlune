package planning_test

import (
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/state"
)

func TestUndeclaredTOMLEntryIsRemovedInEveryDeclarationForm(t *testing.T) {
	compilation := tomlCompilation(`{"command":"/bin/cat","env":{"A":"1"}}`)
	undeclared := adapter.Compilation{Client: compilation.Client}

	for _, test := range []struct {
		before string
		after  string
	}{
		{
			before: "model = 'm' # keep\n\n[mcp_servers.probe]\ncommand = '/bin/cat'\n\n[mcp_servers.probe.env]\nA = '1'\n\n[mcp_servers.other]\ncommand = 'keep' # keep\n",
			after:  "model = 'm' # keep\n\n[mcp_servers.other]\ncommand = 'keep' # keep\n",
		},
		{
			before: "[mcp_servers]\nother = { command = 'keep' }\nprobe = { command = '/bin/cat', env = { A = '1' } }\n\n[projects.'local path']\ntrust_level = 'trusted'\n",
			after:  "[mcp_servers]\nother = { command = 'keep' }\n\n[projects.'local path']\ntrust_level = 'trusted'\n",
		},
		{
			before: "mcp_servers.probe.command = '/bin/cat'\nmcp_servers.probe.env.A = '1'\nlarge = 9_007_199_254_740_993\n",
			after:  "large = 9_007_199_254_740_993\n",
		},
		{
			before: "[mcp_servers.probe]\ncommand = '/bin/cat'\nenv = { A = '1' }",
			after:  "",
		},
		{
			// Comments inside the entry go with it; those around it stay.
			before: "# about probe\n[mcp_servers.probe]\n# local note\ncommand = '/bin/cat'\n\n  # another\nenv = { A = '1' }\n\n# about other\n[mcp_servers.other]\ncommand = 'keep'\n",
			after:  "# about probe\n\n# about other\n[mcp_servers.other]\ncommand = 'keep'\n",
		},
		{
			// One blank line stays where none follows the entry.
			before: "model = 'm'\n\n\n[mcp_servers.probe]\ncommand = '/bin/cat'\nenv = { A = '1' }\n# about other\n[mcp_servers.other]\ncommand = 'keep'\n",
			after:  "model = 'm'\n\n# about other\n[mcp_servers.other]\ncommand = 'keep'\n",
		},
		{
			before: "mcp_servers.probe.command = '/bin/cat'\n# about other\nmcp_servers.other.command = 'keep'\nmcp_servers.probe.env.A = '1'\n",
			after:  "# about other\nmcp_servers.other.command = 'keep'\n",
		},
	} {
		observed := map[string]state.Snapshot{codexConfigPath: {
			Exists:  true,
			Content: []byte(test.before),
		}}

		// Ownership comes from a document that already holds the entry.
		owned, err := planning.Reconcile(compilation, planning.Ownership{}, map[string]state.Snapshot{codexConfigPath: {}}, nil, nil)
		if err != nil {
			t.Fatal(err)
		}

		removed, err := planning.Reconcile(undeclared, owned.NextOwnership, observed, nil, nil)
		if err != nil {
			t.Fatalf("%q: %v", test.before, err)
		}

		if len(removed.Changes) != 1 || removed.Changes[0].Action != "update" || string(removed.Changes[0].After.Content) != test.after {
			t.Fatalf("removed %q into %q, want %q", test.before, removed.Changes[0].After.Content, test.after)
		}

		if len(removed.NextOwnership.Records) != 0 || len(removed.Removed) != 1 {
			t.Fatalf("ownership survived removal: %#v", removed)
		}

		edited := map[string]state.Snapshot{codexConfigPath: {
			Exists:  true,
			Content: []byte(strings.Replace(test.before, "/bin/cat", "/bin/edited", 1)),
		}}

		if _, err := planning.Reconcile(undeclared, owned.NextOwnership, edited, nil, nil); err == nil || !strings.Contains(err.Error(), "changed or deleted after OpenLune wrote it") {
			t.Fatalf("edited entry was removed: %v", err)
		}
	}
}
