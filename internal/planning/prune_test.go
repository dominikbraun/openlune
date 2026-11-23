package planning_test

import (
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/state"
)

func TestPruneRemovesTOMLEntryInEveryDeclarationForm(t *testing.T) {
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
	} {
		observed := map[string]state.Snapshot{codexConfigPath: {
			Exists:  true,
			Content: []byte(test.before),
		}}

		// Ownership comes from a document that already holds the entry.
		owned, err := planning.Reconcile(compilation, planning.Ownership{}, map[string]state.Snapshot{codexConfigPath: {}}, nil, nil, false)
		if err != nil {
			t.Fatal(err)
		}

		pruned, err := planning.Reconcile(undeclared, owned.NextOwnership, observed, nil, nil, true)
		if err != nil {
			t.Fatalf("%q: %v", test.before, err)
		}

		if len(pruned.Changes) != 1 || pruned.Changes[0].Action != "update" || string(pruned.Changes[0].After.Content) != test.after {
			t.Fatalf("pruned %q into %q, want %q", test.before, pruned.Changes[0].After.Content, test.after)
		}

		if len(pruned.NextOwnership.Records) != 0 || len(pruned.Retained) != 0 || len(pruned.Removed) != 1 {
			t.Fatalf("ownership survived prune: %#v", pruned)
		}

		edited := map[string]state.Snapshot{codexConfigPath: {
			Exists:  true,
			Content: []byte(strings.Replace(test.before, "/bin/cat", "/bin/edited", 1)),
		}}

		if _, err := planning.Reconcile(undeclared, owned.NextOwnership, edited, nil, nil, true); err == nil || !strings.Contains(err.Error(), "locally modified") {
			t.Fatalf("edited entry was pruned: %v", err)
		}
	}
}
