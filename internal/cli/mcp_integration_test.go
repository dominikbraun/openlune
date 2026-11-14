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

	if err := mise.CheckPlatform(); err != nil {
		t.Skip(err)
	}

	copilot, err := exec.LookPath("copilot")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	directory := t.TempDir()
	binary := filepath.Join(directory, "openlune")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.CommandContext(ctx, "go", "build", "-o", binary, "../../cmd/openlune")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v: %s", err, output)
	}

	root := filepath.Join(directory, "project")
	home := filepath.Join(directory, "home")
	for _, name := range []string{filepath.Join(root, "openlune"), home} {
		if err := os.MkdirAll(name, 0700); err != nil {
			t.Fatal(err)
		}
	}

	root, err = filepath.EvalSymlinks(root)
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

	manifest := fmt.Sprintf(`version: "0.1"
mcp:
  smoke:
    transport: stdio
    command: %s
    args: [%s]
    env: {PYTHONDONTWRITEBYTECODE: "1"}
    tools: [visible]
    initialize:
      command: %s
      args: ["--version"]
    install:
      tools:
        - {tool: python, version: "3.13.9"}
`, pythonCommand, serverPathJSON, pythonCommand)
	if err := os.WriteFile(filepath.Join(root, "openlune/manifest.yaml"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}

	baseEnvironment := []string{
		"HOME=" + home,
		"PATH=" + os.Getenv("PATH"),
		"TMPDIR=" + directory,
		"COPILOT_HOME=" + filepath.Join(home, ".copilot"),
		"COPILOT_AUTO_UPDATE=false",
		"COPILOT_TELEMETRY_DISABLED=true",
		"COPILOT_OFFLINE=true",
		"USE_TGREP=false",
	}

	if runtime.GOOS == "windows" {
		baseEnvironment = append(baseEnvironment,
			"USERPROFILE="+home,
			"APPDATA="+filepath.Join(home, "AppData", "Roaming"),
			"LOCALAPPDATA="+filepath.Join(home, "AppData", "Local"),
			"TEMP="+directory,
			"TMP="+directory,
		)
		for _, key := range []string{"SystemRoot", "COMSPEC", "PATHEXT"} {
			if value, ok := os.LookupEnv(key); ok {
				baseEnvironment = append(baseEnvironment, key+"="+value)
			}
		}
	}

	run := func(executable string, environment []string, arguments ...string) []byte {
		t.Helper()
		command, err := processcommand.CommandContext(ctx, root, executable, arguments...)
		if err != nil {
			t.Fatal(err)
		}

		command.Env = environment
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v: %s", executable, arguments, err, output)
		}

		return output
	}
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
	preview := run(binary, baseEnvironment, "plan", "--client", "copilot-cli")
	if !bytes.Contains(preview, []byte("install declared dependencies")) {
		t.Fatal("fresh offline plan did not report pending installation")
	}

	fresh := run(binary, baseEnvironment, "apply", "--yes")
	if !bytes.Contains(fresh, []byte("Prepared dependencies: 1 environment(s) installed.")) || !bytes.Contains(fresh, []byte("Initialized 1 MCP server(s)")) {
		t.Fatalf("fresh apply did not install and initialize: %s", fresh)
	}

	// Native launch and unchanged reuse must work without managed mise.
	if err := os.Rename(filepath.Join(root, ".openlune/provision/mise"), filepath.Join(directory, "mise-hidden")); err != nil {
		t.Fatal(err)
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

		writer.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(writer, "data: {\"id\":\"smoke\",\"object\":\"chat.completion.chunk\",\"model\":\"gpt-4o\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"OpenLune MCP smoke complete.\"},\"finish_reason\":null}]}\n\n")
		fmt.Fprint(writer, "data: {\"id\":\"smoke\",\"object\":\"chat.completion.chunk\",\"model\":\"gpt-4o\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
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
		"-p", "Reply with the smoke result without calling tools.",
	)
	if !bytes.Contains(clientOutput, []byte("OpenLune MCP smoke complete.")) {
		t.Fatalf("client did not complete against local provider: %s", clientOutput)
	}

	evidence, err := os.ReadFile(filepath.Join(root, "client-evidence.jsonl"))
	if err != nil || !bytes.Contains(evidence, []byte(`"method": "initialize"`)) || !bytes.Contains(evidence, []byte(`"method": "tools/list"`)) || !bytes.Contains(bytes.ReplaceAll(evidence, []byte(`\\`), []byte("/")), []byte("/.openlune/provision/installations/")) || !bytes.Contains(evidence, []byte("3.13.9")) {
		t.Fatalf("native client did not launch and discover MCP: %v: %s", err, evidence)
	}

	mutex.Lock()
	requestBytes := bytes.Join(requests, []byte("\n"))
	requestCount := len(requests)
	mutex.Unlock()
	if !bytes.Contains(requestBytes, []byte("visible")) || bytes.Contains(requestBytes, []byte("hidden_probe_tool")) {
		t.Fatalf("native exposure filter did not reach the model request: %s", requestBytes)
	}

	before := integrationMetadata(t, root)
	repeat := run(binary, baseEnvironment, "apply", "--yes")
	if !bytes.Contains(repeat, []byte("Declared environment configuration is unchanged.")) || bytes.Contains(repeat, []byte("Prepared dependencies:")) || bytes.Contains(repeat, []byte("Initialized 1")) {
		t.Fatalf("repeat apply was not unchanged: %s", repeat)
	}

	after := integrationMetadata(t, root)
	if !bytes.Equal(before, after) {
		t.Fatal("repeat apply changed repository or private installation files")
	}

	run(binary, baseEnvironment, "verify")
	t.Logf("Client: %s; host: %s/%s; native discovery and initialize/tools/list succeeded with managed mise unavailable; the server reported managed Python 3.13.9; explicit exposure retained visible and excluded hidden_probe_tool; repeat apply made no writes. Local provider requests: %d. No paid model call or MCP tool invocation.", strings.TrimSpace(string(version)), runtime.GOOS, runtime.GOARCH, requestCount)
}

func integrationMetadata(t *testing.T, root string) []byte {
	t.Helper()
	metadata := make(map[string]string)
	err := filepath.WalkDir(root, func(name string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		info, err := entry.Info()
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

const smokeMCPServer = `import json, sys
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
    else:
        print(json.dumps({"jsonrpc": "2.0", "id": request["id"], "error": {"code": -32601, "message": "not implemented by smoke fixture"}}), flush=True)
        continue
    print(json.dumps({"jsonrpc": "2.0", "id": request["id"], "result": result}), flush=True)
`
