package cli_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// This opt-in check uses Claude's MCP health command, with no model or tool call.
func TestClaudeMCPIntegration(t *testing.T) {
	if os.Getenv("OPENLUNE_CLAUDE_MCP_INTEGRATION") != "1" {
		t.Skip("set OPENLUNE_CLAUDE_MCP_INTEGRATION=1 for real managed installation and Claude launch")
	}

	claude, err := exec.LookPath("claude")
	if err != nil {
		t.Fatal(err)
	}

	fixture := newNativeMCPFixture(t, nil, true)

	// A local Streamable HTTP server that answers initialization and tool listing.
	web := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var message struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				ProtocolVersion string `json:"protocolVersion"`
			} `json:"params"`
		}
		if request.Method != http.MethodPost || json.NewDecoder(request.Body).Decode(&message) != nil {
			http.Error(writer, "expected a JSON-RPC POST", http.StatusMethodNotAllowed)
			return
		}

		result := map[string]any{}

		switch message.Method {
		case "initialize":
			result = map[string]any{
				"protocolVersion": message.Params.ProtocolVersion,
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo": map[string]any{
					"name":    "openlune-web",
					"version": "1",
				},
			}
		case "tools/list":
			result["tools"] = []any{}
		case "ping":
		default:
			writer.WriteHeader(http.StatusAccepted)
			return
		}

		writer.Header().Set("Content-Type", "application/json")
		json.NewEncoder(writer).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      message.ID,
			"result":  result,
		})
	}))
	t.Cleanup(web.Close)

	manifestPath := filepath.Join(fixture.root, "openlune/manifest.yaml")
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}

	manifest = append(manifest, "  web:\n    transport: http\n    url: "+web.URL+"/mcp\n"...)
	if err := os.WriteFile(manifestPath, manifest, 0600); err != nil {
		t.Fatal(err)
	}

	config := filepath.Join(fixture.home, ".claude")
	if err := os.MkdirAll(config, 0700); err != nil {
		t.Fatal(err)
	}

	fixture.environment = append(fixture.environment,
		"CLAUDE_CONFIG_DIR="+config,
		"DISABLE_AUTOUPDATER=1",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		"DISABLE_TELEMETRY=1",
		"DISABLE_ERROR_REPORTING=1",
	)
	version := fixture.run(claude, fixture.environment, "--version")
	fixture.run(fixture.binary, fixture.environment, "plan", "--client", "claude-code", "--plain")
	fresh := fixture.run(fixture.binary, fixture.environment, "apply", "--yes", "--plain")
	if !bytes.Contains(fresh, []byte("✓ Installed MCP server")) || !bytes.Contains(fresh, []byte("will run")) || !bytes.Contains(fresh, []byte("✓ Setup applied for")) {
		t.Fatalf("fresh apply did not install and initialize: %s", fresh)
	}

	content, err := os.ReadFile(filepath.Join(fixture.root, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}

	var native struct {
		Servers map[string]struct {
			Command string   `json:"command"`
			Tools   []string `json:"tools"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(content, &native); err != nil {
		t.Fatal(err)
	}

	entry := native.Servers["smoke"]
	if entry.Command != fixture.binary || len(entry.Tools) != 1 || entry.Tools[0] != "*" {
		t.Fatalf("expected OpenLune saved launch with inherited exposure: %s", content)
	}

	fixture.run(fixture.binary, fixture.environment, "verify", "--plain")
	if err := os.Rename(filepath.Join(fixture.root, ".openlune/provision/mise"), filepath.Join(fixture.directory, "mise-hidden")); err != nil {
		t.Fatal(err)
	}

	// Trust and approve only this disposable project in the isolated client home.
	trust, _ := json.Marshal(map[string]any{
		"projects": map[string]any{
			fixture.root: map[string]any{
				"hasTrustDialogAccepted": true,
				"enabledMcpjsonServers":  []string{"smoke", "web"},
			},
		},
	})
	if err := os.WriteFile(filepath.Join(config, ".claude.json"), trust, 0600); err != nil {
		t.Fatal(err)
	}

	settingsDirectory := filepath.Join(fixture.root, ".claude")
	if err := os.MkdirAll(settingsDirectory, 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(settingsDirectory, "settings.local.json"), []byte(`{"enableAllProjectMcpServers":true}`), 0600); err != nil {
		t.Fatal(err)
	}

	for _, server := range []string{"smoke", "web"} {
		connected := fixture.run(claude, fixture.environment, "mcp", "get", server)
		if !bytes.Contains(connected, []byte("Connected")) {
			t.Fatalf("Claude did not connect to MCP server %s: %s", server, connected)
		}
	}

	fixture.checkConnection()
	fixture.checkReuse()
	t.Logf("Client: %s; host: %s/%s; managed MCP initialize/tools/list and unchanged reuse passed with mise unavailable; local HTTP MCP connected. No model or MCP tool call.", strings.TrimSpace(string(version)), runtime.GOOS, runtime.GOARCH)
}
