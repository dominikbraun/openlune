package adapter_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/antigravity"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/codex"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/adapter/cursor"
	"github.com/dominikbraun/openlune/internal/spec"
)

func plainServer() spec.MCPServer {
	return spec.MCPServer{
		Name:        "tracker",
		Transport:   "stdio",
		Command:     "npx",
		Arguments:   []string{"-y", "tracker-mcp", "$5 {literal}", ""},
		Environment: map[string]string{"MODE": "read-only"},
		EnvironmentFrom: map[string]spec.EnvironmentSources{
			// The first env: source wins, even after a secret.
			"API_KEY": {"secret:tracker", "env:TRACKER_KEY", "env:OTHER"},
			// A secret alone reads the variable of the target's own name.
			"TRACKER_TOKEN": {"secret:tracker-token"},
			"REGION":        {"env:REGION"},
			// Codex forwards a target whose own name is a later source.
			"SESSION_ID": {"env:SESSION", "env:SESSION_ID"},
		},
		Install: &spec.MCPInstallation{Tools: []spec.MCPToolRequirement{{
			Tool:    "node",
			Version: "22",
		}}},
		Initialize: &spec.Initializer{Command: "npx"},
	}
}

type plainEntry struct {
	Command     string            `json:"command"`
	Arguments   []string          `json:"args"`
	Environment map[string]string `json:"env"`
	Forwarded   []string          `json:"env_vars"`
}

func compilePlain(t *testing.T, implementation adapter.Adapter, server spec.MCPServer) (adapter.Compilation, []plainEntry) {
	t.Helper()

	compiled, err := implementation.Compile(spec.Setup{MCP: map[string]spec.MCPServer{"tracker": server}})
	if err != nil {
		t.Fatalf("%s: %v", implementation.Definition().Client, err)
	}

	var entries []plainEntry

	for _, entry := range compiled.Entries {
		if strings.Contains(string(entry.Content), "mcp run") {
			t.Fatalf("%s rendered the launcher: %s", implementation.Definition().Client, entry.Content)
		}

		var native plainEntry
		if err := json.Unmarshal(entry.Content, &native); err != nil {
			t.Fatal(err)
		}

		entries = append(entries, native)
	}

	return compiled, entries
}

func TestPlainStdioEntriesReferenceTheClientEnvironment(t *testing.T) {
	declared := plainServer()
	arguments := []string{"-y", "tracker-mcp", "$5 {literal}", ""}
	disclosure := "Set REGION, SESSION, TRACKER_KEY, TRACKER_TOKEN in the environment"

	tests := []struct {
		implementation adapter.Adapter
		environment    map[string]string
		forwarded      []string
		deviations     []string
		disclosure     string
	}{
		{
			implementation: claudecode.Adapter{},
			environment: map[string]string{
				"MODE":          "read-only",
				"API_KEY":       "${TRACKER_KEY}",
				"TRACKER_TOKEN": "${TRACKER_TOKEN}",
				"REGION":        "${REGION}",
				"SESSION_ID":    "${SESSION}",
			},
			disclosure: disclosure,
		},
		{
			implementation: copilot.Adapter{},
			environment: map[string]string{
				"MODE":          "read-only",
				"API_KEY":       "${TRACKER_KEY}",
				"TRACKER_TOKEN": "${TRACKER_TOKEN}",
				"REGION":        "${REGION}",
				"SESSION_ID":    "${SESSION}",
			},
			disclosure: disclosure,
		},
		{
			implementation: cursor.Adapter{},
			environment: map[string]string{
				"MODE":          "read-only",
				"API_KEY":       "${env:TRACKER_KEY}",
				"TRACKER_TOKEN": "${env:TRACKER_TOKEN}",
				"REGION":        "${env:REGION}",
				"SESSION_ID":    "${env:SESSION}",
			},
			disclosure: disclosure,
		},
		{
			implementation: codex.Adapter{},
			environment:    map[string]string{"MODE": "read-only"},
			forwarded:      []string{"REGION", "SESSION_ID", "TRACKER_TOKEN"},
			deviations:     []string{"API_KEY, which reads TRACKER_KEY, is omitted and the server starts without it. To keep it, read the target from the variable of its own name (API_KEY: env:API_KEY)."},
			disclosure:     "Set REGION, SESSION_ID, TRACKER_TOKEN in the environment",
		},
		{
			implementation: antigravity.Adapter{},
			environment:    map[string]string{"MODE": "read-only"},
			deviations:     []string{"API_KEY, which reads TRACKER_KEY, is omitted and the server starts without it. To keep it, read the target from the variable of its own name (API_KEY: env:API_KEY)."},
			disclosure:     "Set REGION, SESSION_ID, TRACKER_TOKEN in the environment",
		},
	}

	var shared []byte

	for _, test := range tests {
		id := test.implementation.Definition().Client
		compiled, entries := compilePlain(t, test.implementation, declared)

		for _, native := range entries {
			if native.Command != "npx" || !reflect.DeepEqual(native.Arguments, arguments) || !reflect.DeepEqual(native.Environment, test.environment) || !reflect.DeepEqual(native.Forwarded, test.forwarded) {
				t.Fatalf("%s rendered %#v", id, native)
			}
		}

		if len(compiled.Deviations) != len(test.deviations) {
			t.Fatalf("%s deviations = %#v", id, compiled.Deviations)
		}

		for index, deviation := range compiled.Deviations {
			resource := spec.Resource{
				Kind: spec.MCPKind,
				ID:   "tracker",
			}
			if deviation.Resource != resource || !strings.Contains(deviation.Message, test.deviations[index]) {
				t.Fatalf("%s deviation %d = %#v", id, index, deviation)
			}
		}

		disclosures := compiled.MCP["tracker"].Disclosures
		if test.disclosure == "" && disclosures != nil || test.disclosure != "" && (len(disclosures) != 1 || !strings.HasPrefix(disclosures[0], test.disclosure)) {
			t.Fatalf("%s disclosures = %#v", id, disclosures)
		}

		// Copilot and Claude Code share .mcp.json; their entries must agree.
		if id == "copilot" || id == "claude-code" {
			for _, entry := range compiled.Entries {
				if shared == nil {
					shared = entry.Content
				}

				if string(entry.Content) != string(shared) {
					t.Fatalf("%s rendered a different shared entry: %s != %s", id, entry.Content, shared)
				}
			}
		}
	}
}

func TestPlainStdioEntriesWithoutEnvironmentOmitIt(t *testing.T) {
	server := spec.MCPServer{
		Name:      "tracker",
		Transport: "stdio",
		Command:   "./bin/tracker",
	}

	for _, implementation := range []adapter.Adapter{claudecode.Adapter{}, copilot.Adapter{}, cursor.Adapter{}, codex.Adapter{}, antigravity.Adapter{}} {
		compiled, entries := compilePlain(t, implementation, server)

		for index, native := range entries {
			if native.Command != "./bin/tracker" || native.Arguments == nil || len(native.Arguments) != 0 || native.Environment != nil || native.Forwarded != nil || strings.Contains(string(compiled.Entries[index].Content), `"env`) {
				t.Fatalf("%s rendered %s", implementation.Definition().Client, compiled.Entries[index].Content)
			}
		}

		if compiled.Deviations != nil || compiled.MCP["tracker"].Disclosures != nil {
			t.Fatalf("%s: %#v %#v", implementation.Definition().Client, compiled.Deviations, compiled.MCP["tracker"].Disclosures)
		}
	}
}

func TestPlainStdioRejectsTextTheClientWouldExpand(t *testing.T) {
	expanding := map[string]bool{
		"claude-code": true,
		"copilot":     true,
		"cursor":      true,
	}

	tests := []struct {
		name      string
		change    func(*spec.MCPServer)
		field     string
		rejecting map[string]bool
	}{
		{
			name:      "command",
			change:    func(server *spec.MCPServer) { server.Command = "${HOME}/bin/tracker" },
			field:     "command",
			rejecting: expanding,
		},
		{
			name:      "argument",
			change:    func(server *spec.MCPServer) { server.Arguments = []string{"--root", "${workspaceFolder}"} },
			field:     "args[1]",
			rejecting: expanding,
		},
		{
			name:      "env",
			change:    func(server *spec.MCPServer) { server.Environment = map[string]string{"PATH_PREFIX": "${env:HOME}"} },
			field:     "env.PATH_PREFIX",
			rejecting: expanding,
		},
		{
			name:      "bare variable",
			change:    func(server *spec.MCPServer) { server.Arguments = []string{"$HOME"} },
			field:     "args[0]",
			rejecting: map[string]bool{"copilot": true},
		},
		{
			name: "variable name outside the reference syntax",
			change: func(server *spec.MCPServer) {
				server.EnvironmentFrom = map[string]spec.EnvironmentSources{"TOKEN": {"env:A}B"}}
			},
			field:     "envFrom.TOKEN",
			rejecting: expanding,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := spec.MCPServer{
				Name:      "tracker",
				Transport: "stdio",
				Command:   "tracker",
			}
			test.change(&server)

			for _, implementation := range []adapter.Adapter{claudecode.Adapter{}, copilot.Adapter{}, cursor.Adapter{}, codex.Adapter{}, antigravity.Adapter{}} {
				id := string(implementation.Definition().Client)
				_, err := implementation.Compile(spec.Setup{MCP: map[string]spec.MCPServer{"tracker": server}})

				if !test.rejecting[id] {
					if err != nil {
						t.Fatalf("%s rejected text it passes literally: %v", id, err)
					}

					continue
				}

				if err == nil || !strings.Contains(err.Error(), "tracker") || !strings.Contains(err.Error(), test.field) {
					t.Fatalf("%s did not reject %s with its resource: %v", id, test.field, err)
				}
			}
		})
	}
}

func TestLaunchedStdioEntriesKeepServerTextOutOfNativeConfiguration(t *testing.T) {
	server := plainServer()
	server.Command = "${HOME}/bin/tracker"
	server.Launcher = &spec.MCPLauncher{
		Command:   "/stable/openlune",
		Arguments: []string{"mcp", "run", "--server", "tracker"},
	}

	for _, implementation := range []adapter.Adapter{claudecode.Adapter{}, copilot.Adapter{}, cursor.Adapter{}, codex.Adapter{}, antigravity.Adapter{}} {
		compiled, err := implementation.Compile(spec.Setup{MCP: map[string]spec.MCPServer{"tracker": server}})
		if err != nil || compiled.Deviations != nil || compiled.MCP["tracker"].Disclosures != nil {
			t.Fatalf("%s: %#v %v", implementation.Definition().Client, compiled, err)
		}

		for _, entry := range compiled.Entries {
			if strings.Contains(string(entry.Content), "HOME") || strings.Contains(string(entry.Content), "read-only") || !strings.Contains(string(entry.Content), "/stable/openlune") {
				t.Fatalf("%s rendered server text beside the launcher: %s", implementation.Definition().Client, entry.Content)
			}
		}
	}
}
