package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestInstallBindingActionsSelectDeclaredLaunch(t *testing.T) {
	requirePOSIXFixture(t, "fixture uses /bin/cat as the checked launcher and external command")

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	saved := launches{
		Version:        1,
		RepositoryRoot: root,
		Servers:        map[string]binding{"existing": {External: &ExternalLaunch{Command: "/bin/cat"}}},
	}

	content, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(root, ".openlune"), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, LaunchPath), content, 0600); err != nil {
		t.Fatal(err)
	}

	servers := map[string]spec.MCPServer{}

	for _, id := range []string{"existing", "fresh"} {
		servers[id] = spec.MCPServer{
			Name:      id,
			Transport: "stdio",
			Command:   "new-command",
			Install: &spec.MCPInstallation{Tools: []spec.MCPToolRequirement{
				{
					Tool:    "node",
					Version: "24",
				},
			}},
		}
	}

	if err := os.Mkdir(filepath.Join(root, "openlune"), 0700); err != nil {
		t.Fatal(err)
	}

	result, _, err := Prepare(context.Background(), root, "/bin/cat", nil, servers, Overrides{})
	if err != nil {
		t.Fatal(err)
	}

	for _, server := range result.Servers {
		want := "create"

		if server.ID == "existing" {
			want = "update"
		}

		if server.Status != Install || server.ConfigurationAction != want {
			t.Fatalf("incorrect pending action: %#v", server)
		}
	}

	proposed, err := decodeLaunches(result.LaunchFile.Content, root, func() (string, error) { return Storage(root), nil })
	if err != nil {
		t.Fatal(err)
	}

	if proposed.Servers["existing"].External != nil || proposed.Servers["existing"].RecordPath != result.Servers[0].RecordPath {
		t.Fatal("pending replacement did not select declared installation")
	}
}

func TestBindingActionsMatchPersistedLaunch(t *testing.T) {
	requirePOSIXFixture(t, "fixture uses /bin/cat as the checked launcher and external command")

	for _, test := range []struct {
		name       string
		initialize bool
		change     func(*spec.MCPServer)
		wantAction string
	}{
		{
			name:   "empty server arguments",
			change: func(server *spec.MCPServer) { server.Arguments = []string{} },
		},
		{
			name:   "empty environment sources",
			change: func(server *spec.MCPServer) { server.EnvironmentFrom = map[string]spec.EnvironmentSources{} },
		},
		{
			name: "new environment source",
			change: func(server *spec.MCPServer) {
				server.EnvironmentFrom = map[string]spec.EnvironmentSources{"TOKEN": {"env:SOURCE"}}
			},
			wantAction: "update",
		},
		{
			name:   "empty server environment",
			change: func(server *spec.MCPServer) { server.Environment = map[string]string{} },
		},
		{
			name:       "empty initializer arguments",
			initialize: true,
			change: func(server *spec.MCPServer) {
				server.Initialize.Arguments = []string{}
			},
		},
		{
			name:       "empty initializer environment",
			initialize: true,
			change: func(server *spec.MCPServer) {
				server.Initialize.Environment = map[string]string{}
			},
		},
		{
			name:       "empty argument value",
			change:     func(server *spec.MCPServer) { server.Arguments = []string{""} },
			wantAction: "update",
		},
		{
			name:       "empty environment value",
			change:     func(server *spec.MCPServer) { server.Environment = map[string]string{"OPENLUNE_TEST": ""} },
			wantAction: "update",
		},
		{
			name:       "empty initializer argument value",
			initialize: true,
			change:     func(server *spec.MCPServer) { server.Initialize.Arguments = []string{""} },
			wantAction: "update",
		},
		{
			name:       "empty initializer environment value",
			initialize: true,
			change:     func(server *spec.MCPServer) { server.Initialize.Environment = map[string]string{"OPENLUNE_TEST": ""} },
			wantAction: "update",
		},
		{
			name:       "removed initializer",
			initialize: true,
			change:     func(server *spec.MCPServer) { server.Initialize = nil },
			wantAction: "update",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}

			if err := os.Mkdir(filepath.Join(root, "openlune"), 0700); err != nil {
				t.Fatal(err)
			}

			server := spec.MCPServer{
				Name:      "external",
				Transport: "stdio",
				Command:   "/bin/cat",
			}

			if test.initialize {
				server.Initialize = &initialization.Declaration{Command: "/bin/cat"}
			}

			prepare := func() Plan {
				t.Helper()

				result, _, err := Prepare(context.Background(), root, "/bin/cat", nil, map[string]spec.MCPServer{"external": server}, Overrides{})
				if err != nil {
					t.Fatal(err)
				}

				return result
			}

			if test.wantAction == "" {
				test.change(&server)
			}

			first := prepare()
			if first.Servers[0].ConfigurationAction != "create" {
				t.Fatalf("first action = %q, want create", first.Servers[0].ConfigurationAction)
			}

			if err := os.Mkdir(filepath.Join(root, ".openlune"), 0700); err != nil {
				t.Fatal(err)
			}

			if err := os.WriteFile(filepath.Join(root, LaunchPath), first.LaunchFile.Content, 0600); err != nil {
				t.Fatal(err)
			}

			test.change(&server)
			repeated := prepare()
			if got := repeated.Servers[0].ConfigurationAction; got != test.wantAction {
				t.Fatalf("repeat action = %q, want %q", got, test.wantAction)
			}

			if unchanged := bytes.Equal(first.LaunchFile.Content, repeated.LaunchFile.Content); unchanged != (test.wantAction == "") {
				t.Fatalf("launch bytes unchanged = %t, action = %q", unchanged, test.wantAction)
			}
		})
	}
}
