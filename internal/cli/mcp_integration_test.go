package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/processcommand"
)

// This opt-in check downloads a managed Python and runs the installed Copilot
// client against a local model stub. It makes no paid model calls. Every client
// setting and output uses a temporary repository and fake home.
func TestNativeMCPIntegration(t *testing.T) {
	if os.Getenv("OPENLUNE_MCP_INTEGRATION") != "1" {
		t.Skip("set OPENLUNE_MCP_INTEGRATION=1 for real managed installation and Copilot launch")
	}

	copilot, err := exec.LookPath("copilot")
	if err != nil {
		t.Fatal(err)
	}

	managed := os.Getenv("OPENLUNE_MCP_EXTERNAL") != "1"
	fixture := newNativeMCPFixture(t, []string{"visible"}, managed)
	fixture.declareHTTPServer("web_probe_tool")
	root, home, binary, directory := fixture.root, fixture.home, fixture.binary, fixture.directory
	run := fixture.run
	baseEnvironment := append(fixture.environment,
		"COPILOT_HOME="+filepath.Join(home, ".copilot"),
		"COPILOT_AUTO_UPDATE=false",
		"COPILOT_TELEMETRY_DISABLED=true",
		"COPILOT_OFFLINE=true",
		"USE_TGREP=false",
	)

	fixture.environment = baseEnvironment

	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}

	run(git, baseEnvironment, "init", "-q")
	// Trust only this temporary repository in the isolated client home. This
	// uses the client's saved folder-trust setting, without granting tool use.
	if err := os.MkdirAll(filepath.Join(home, ".copilot"), 0700); err != nil {
		t.Fatal(err)
	}

	trust, _ := json.Marshal(map[string]any{"trustedFolders": []string{root}})
	if err := os.WriteFile(filepath.Join(home, ".copilot/config.json"), trust, 0600); err != nil {
		t.Fatal(err)
	}

	version := run(copilot, baseEnvironment, "--version")
	preview := run(binary, baseEnvironment, "plan", "--client", "copilot")
	if managed && !bytes.Contains(preview, []byte("python@3.13.9")) {
		t.Fatal("fresh offline plan did not report pending installation")
	}

	fresh := run(binary, baseEnvironment, "apply", "--yes")
	if managed && !bytes.Contains(fresh, []byte("✓ Installed MCP server")) || !bytes.Contains(fresh, []byte("will run")) || !bytes.Contains(fresh, []byte("✓ Setup applied for")) {
		t.Fatalf("fresh apply did not install and initialize: %s", fresh)
	}

	checkDiscovery := func(destination string) {
		t.Helper()
		discovered := run(copilot, baseEnvironment, "mcp", "get", "smoke", "--json")
		var servers map[string]struct {
			SourcePath string `json:"sourcePath"`
			Enabled    bool   `json:"enabled"`
		}
		if err := json.Unmarshal(discovered, &servers); err != nil || len(servers) != 1 || !servers["smoke"].Enabled || servers["smoke"].SourcePath != filepath.Join(root, destination) {
			t.Fatalf("native Copilot discovery from %s: %s, %v", destination, discovered, err)
		}
	}

	checkDiscovery(".mcp.json")
	rootConfig := filepath.Join(root, ".mcp.json")
	hiddenConfig := filepath.Join(directory, "root-mcp-hidden.json")
	if err := os.Rename(rootConfig, hiddenConfig); err != nil {
		t.Fatal(err)
	}

	func() {
		defer func() {
			if err := os.Rename(hiddenConfig, rootConfig); err != nil {
				t.Fatal(err)
			}
		}()
		checkDiscovery(".github/mcp.json")
	}()

	// Native launch and unchanged reuse must work without managed mise.
	if managed {
		if err := os.Rename(filepath.Join(root, ".openlune/provision/mise"), filepath.Join(directory, "mise-hidden")); err != nil {
			t.Fatal(err)
		}
	}

	var mutex sync.Mutex
	var requests [][]byte
	provider := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		content, _ := io.ReadAll(request.Body)
		mutex.Lock()
		requests = append(requests, content)
		mutex.Unlock()

		if strings.HasSuffix(request.URL.Path, "/models") {
			writer.Header().Set("Content-Type", "application/json")
			fmt.Fprint(writer, `{"object":"list","data":[{"id":"gpt-4o","object":"model","owned_by":"local"}]}`)
			return
		}

		if !strings.HasSuffix(request.URL.Path, "/chat/completions") {
			http.Error(writer, "unexpected local provider path", http.StatusNotFound)
			return
		}

		var completion struct {
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
			Tools []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}

		if err := json.Unmarshal(content, &completion); err != nil {
			http.Error(writer, err.Error(), http.StatusBadRequest)
			return
		}

		finished := false
		for _, message := range completion.Messages {
			if message.Role == "tool" && strings.Contains(fmt.Sprint(message.Content), "OpenLune inherited smoke value") {
				finished = true
			}
		}

		delta := map[string]any{"role": "assistant", "content": "OpenLune MCP smoke complete."}
		reason := "stop"

		if !finished {
			name := ""
			for _, tool := range completion.Tools {
				if strings.Contains(tool.Function.Name, "visible") && !strings.Contains(tool.Function.Name, "hidden_probe_tool") {
					name = tool.Function.Name
					break
				}
			}

			if name == "" {
				http.Error(writer, "visible MCP tool missing", http.StatusBadRequest)
				return
			}

			delta = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{
				"index": 0, "id": "smoke-call", "type": "function", "function": map[string]any{"name": name, "arguments": "{}"},
			}}}
			reason = "tool_calls"
		}

		writer.Header().Set("Content-Type", "text/event-stream")
		for _, choice := range []any{
			map[string]any{"index": 0, "delta": delta, "finish_reason": nil},
			map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": reason},
		} {
			chunk, _ := json.Marshal(map[string]any{"id": "smoke", "object": "chat.completion.chunk", "model": "gpt-4o", "choices": []any{choice}})
			fmt.Fprintf(writer, "data: %s\n\n", chunk)
		}

		fmt.Fprint(writer, "data: [DONE]\n\n")
	}))
	defer provider.Close()

	clientEnvironment := append(append([]string{}, baseEnvironment...),
		"COPILOT_PROVIDER_BASE_URL="+provider.URL+"/v1",
		"COPILOT_PROVIDER_TYPE=openai",
		"COPILOT_PROVIDER_WIRE_API=completions",
		"COPILOT_MODEL=gpt-4o",
	)
	clientOutput := run(copilot, clientEnvironment,
		"--no-auto-update", "--disable-builtin-mcps",
		"--no-custom-instructions", "--no-ask-user",
		"--allow-tool", "smoke(visible)",
		"-p", "Call the visible smoke MCP tool, then report the smoke result.",
	)
	if !bytes.Contains(clientOutput, []byte("OpenLune MCP smoke complete.")) {
		t.Fatalf("client did not complete against local provider: %s", clientOutput)
	}

	fixture.checkConnection()
	evidence, err := os.ReadFile(filepath.Join(root, "client-evidence.jsonl"))
	if err != nil || !bytes.Contains(evidence, []byte(`"method": "tools/call"`)) {
		t.Fatalf("native MCP tool call missing: %v: %s", err, evidence)
	}

	mutex.Lock()
	requestBytes := bytes.Join(requests, []byte("\n"))
	requestCount := len(requests)
	mutex.Unlock()
	if !bytes.Contains(requestBytes, []byte("visible")) || bytes.Contains(requestBytes, []byte("hidden_probe_tool")) {
		t.Fatalf("native exposure filter did not reach the model request: %s", requestBytes)
	}

	// The HTTP entry carries no tools; Copilot must still offer the server's tool.
	native, err := os.ReadFile(rootConfig)
	if err != nil || bytes.Count(native, []byte(`"tools"`)) != 1 || !bytes.Contains(requestBytes, []byte("web_probe_tool")) {
		t.Fatalf("unrestricted HTTP server did not reach the model request: %v: %s\n%s", err, native, requestBytes)
	}

	fixture.checkReuse()
	t.Logf("Client: %s; host: %s/%s; native discovery, initialize/tools/list and tools/call succeeded using an inherited envFrom value; managed installation=%t; explicit exposure retained visible and excluded hidden_probe_tool; an HTTP entry without tools offered its tool; repeat apply made no writes. Local provider requests: %d. No paid model call.", strings.TrimSpace(string(version)), runtime.GOOS, runtime.GOARCH, managed, requestCount)
}

type nativeMCPFixture struct {
	t           *testing.T
	ctx         context.Context
	directory   string
	binary      string
	root        string
	home        string
	environment []string
	managed     bool
}

func newNativeMCPFixture(t *testing.T, tools []string, managed bool) *nativeMCPFixture {
	t.Helper()
	if err := mise.CheckPlatform(); err != nil {
		t.Skip(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	t.Cleanup(cancel)
	directory := t.TempDir()
	binary := filepath.Join(directory, "openlune")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, "../../cmd/openlune")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v: %s", err, output)
	}

	root := filepath.Join(directory, "project with spaces")
	home := filepath.Join(directory, "home")
	for _, name := range []string{filepath.Join(root, "openlune"), home} {
		if err := os.MkdirAll(name, 0700); err != nil {
			t.Fatal(err)
		}
	}

	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	serverPath := filepath.Join(root, "smoke.py")
	if err := os.WriteFile(serverPath, []byte(smokeMCPServer), 0600); err != nil {
		t.Fatal(err)
	}

	serverPathJSON, _ := json.Marshal(serverPath)
	pythonCommand := "python3"
	if runtime.GOOS == "windows" {
		pythonCommand = "python"
	}

	exposure := ""
	if tools != nil {
		encoded, _ := json.Marshal(tools)
		exposure = "    tools: " + string(encoded) + "\n"
	}

	installation := ""
	if managed {
		installation = "    install:\n      tools:\n        - {tool: python, version: \"3.13.9\"}\n"
	}
	manifest := fmt.Sprintf(`version: "0.1"
mcp:
  smoke:
    transport: stdio
    command: %s
    args: [%s]
    env: {PYTHONDONTWRITEBYTECODE: "1"}
    envFrom: {SMOKE_VALUE: "env:OPENLUNE_SMOKE_INPUT"}
%s    initialize:
      command: %s
      args: ["--version"]
%s`, pythonCommand, serverPathJSON, exposure, pythonCommand, installation)
	if err := os.WriteFile(filepath.Join(root, "openlune/manifest.yaml"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}

	baseEnvironment := []string{
		"HOME=" + home,
		"PATH=" + os.Getenv("PATH"),
		"TMPDIR=" + directory,
		"OPENLUNE_SMOKE_INPUT=OpenLune inherited smoke value",
	}

	if runtime.GOOS == "windows" {
		baseEnvironment = append(baseEnvironment,
			"USERPROFILE="+home,
			"APPDATA="+filepath.Join(home, "AppData", "Roaming"),
			"LOCALAPPDATA="+filepath.Join(home, "AppData", "Local"),
			"TEMP="+directory,
			"TMP="+directory,
		)
		for _, key := range []string{"SystemRoot", "WINDIR", "COMSPEC", "PATHEXT"} {
			if value, ok := os.LookupEnv(key); ok {
				baseEnvironment = append(baseEnvironment, key+"="+value)
			}
		}
	}

	return &nativeMCPFixture{
		t:           t,
		ctx:         ctx,
		directory:   directory,
		binary:      binary,
		root:        root,
		home:        home,
		environment: baseEnvironment,
		managed:     managed,
	}
}

func (f *nativeMCPFixture) run(executable string, environment []string, arguments ...string) []byte {
	f.t.Helper()
	command, err := processcommand.CommandContext(f.ctx, f.root, executable, arguments...)
	if err != nil {
		f.t.Fatal(err)
	}

	command.Env = environment
	output, err := command.CombinedOutput()
	if err != nil {
		f.t.Fatalf("%s %v: %v: %s", executable, arguments, err, output)
	}

	return output
}

// declareHTTPServer adds an unrestricted HTTP server named web to the manifest.
// It is a local Streamable HTTP server that answers initialization and lists
// the given tools.
func (f *nativeMCPFixture) declareHTTPServer(tools ...string) {
	f.t.Helper()

	listed := []any{}

	for _, name := range tools {
		listed = append(listed, map[string]any{
			"name":        name,
			"description": "OpenLune HTTP probe",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		})
	}

	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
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
			result["tools"] = listed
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
	f.t.Cleanup(server.Close)

	manifestPath := filepath.Join(f.root, "openlune/manifest.yaml")
	manifest, err := os.ReadFile(manifestPath)
	if err != nil {
		f.t.Fatal(err)
	}

	manifest = append(manifest, "  web:\n    transport: http\n    url: "+server.URL+"/mcp\n"...)
	if err := os.WriteFile(manifestPath, manifest, 0600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *nativeMCPFixture) checkConnection() {
	f.t.Helper()
	evidence, err := os.ReadFile(filepath.Join(f.root, "client-evidence.jsonl"))
	if err != nil || !bytes.Contains(evidence, []byte(`"method": "initialize"`)) || !bytes.Contains(evidence, []byte(`"method": "tools/list"`)) {
		f.t.Fatalf("native client did not launch and discover MCP: %v: %s", err, evidence)
	}

	if f.managed && (!bytes.Contains(bytes.ReplaceAll(evidence, []byte(`\\`), []byte("/")), []byte("/.openlune/provision/installations/")) || !bytes.Contains(evidence, []byte("3.13.9"))) {
		f.t.Fatalf("native server did not use the managed Python: %s", evidence)
	}
}

func (f *nativeMCPFixture) checkReuse() {
	f.t.Helper()
	before := integrationMetadata(f.t, f.root)
	repeat := f.run(f.binary, f.environment, "apply", "--yes")
	if !bytes.Contains(repeat, []byte("✓ Up to date.")) || bytes.Contains(repeat, []byte("Installed MCP server")) || bytes.Contains(repeat, []byte("will run")) {
		f.t.Fatalf("repeat apply was not unchanged: %s", repeat)
	}

	f.run(f.binary, f.environment, "verify")
	after := integrationMetadata(f.t, f.root)
	if !bytes.Equal(before, after) {
		f.t.Fatal("repeat apply or verify changed repository or private installation files")
	}
}

func integrationMetadata(t *testing.T, root string) []byte {
	t.Helper()
	metadata := make(map[string]string)
	err := filepath.WalkDir(root, func(name string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		// Windows directory listings can lag behind an entry's own metadata.
		info, err := os.Lstat(name)
		if err != nil {
			return err
		}

		metadata[name] = fmt.Sprintf("%v/%d/%d", info.Mode(), info.Size(), info.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	content, _ := json.Marshal(metadata)
	return content
}

const smokeMCPServer = `import json, sys, os
with open("client-evidence.jsonl", "a") as evidence:
    evidence.write(json.dumps({"event": "launch", "executable": sys.executable, "version": sys.version}) + "\n")
for line in sys.stdin:
    request = json.loads(line)
    with open("client-evidence.jsonl", "a") as evidence:
        evidence.write(json.dumps(request) + "\n")
    method = request.get("method")
    if "id" not in request:
        continue
    if method == "initialize":
        result = {"protocolVersion": request["params"]["protocolVersion"], "capabilities": {"tools": {}}, "serverInfo": {"name": "openlune-smoke", "version": "1"}}
    elif method == "tools/list":
        result = {"tools": [{"name": name, "description": "OpenLune smoke probe", "inputSchema": {"type": "object", "properties": {}}} for name in ["visible", "hidden_probe_tool"]]}
    elif method == "tools/call":
        result = {"content": [{"type": "text", "text": os.environ.get("SMOKE_VALUE", "missing inherited smoke value")}]}
    else:
        print(json.dumps({"jsonrpc": "2.0", "id": request["id"], "error": {"code": -32601, "message": "not implemented by smoke fixture"}}), flush=True)
        continue
    print(json.dumps({"jsonrpc": "2.0", "id": request["id"], "result": result}), flush=True)
`
