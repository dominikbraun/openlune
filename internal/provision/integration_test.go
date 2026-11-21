package provision

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/processcommand"
)

func codegraphPlatformBundle() string {
	platform := runtime.GOOS + "-" + strings.ReplaceAll(runtime.GOARCH, "amd64", "x64")

	return "node_modules/.mise/@colbymchenry+codegraph-" + platform + "@1.6.0/node_modules/@colbymchenry/codegraph-" + platform
}

// Opt-in checks use fresh private storage and fake homes. Only the verified
// pinned mise binary may be imported; tools and their caches start empty.
func newIntegrationService(t *testing.T) (*Service, *int, string) {
	t.Helper()

	if os.Getenv("OPENLUNE_PROVISION_INTEGRATION") != "1" {
		t.Skip("set OPENLUNE_PROVISION_INTEGRATION=1 for real tool installation and launch")
	}

	if err := mise.CheckPlatform(); err != nil {
		t.Skip(err)
	}

	storage := integrationStorage(t)
	// Neither the renamed config nor early .miserc settings in an ancestor
	// may affect resolution/installation, even when storage is under a repo.
	writeTestFile(t, filepath.Join(storage, "openlune.mise.toml"), "[tools]\npython = '0.0.0'\n", 0600)
	writeTestFile(t, filepath.Join(storage, ".miserc.toml"), "override_config_filenames = ['must-not-load.toml']\n", 0600)
	writeTestFile(t, filepath.Join(storage, ".tool-versions"), "python 0.0.0\n", 0600)

	downloader, err := mise.NewDownloader(storage, &http.Client{Timeout: 2 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}

	// An optional previously downloaded binary avoids downloading the large
	// release twice. Downloader still verifies the pinned size, hash and mode.
	if source := os.Getenv("OPENLUNE_TEST_MISE_BINARY"); source != "" {
		content, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}

		executable := "mise"
		if runtime.GOOS == "windows" {
			executable += ".exe"
		}
		writeTestFile(t, filepath.Join(storage, "mise", mise.TestedMiseVersion, runtime.GOOS+"-"+runtime.GOARCH, executable), string(content), 0700)
	}

	acquisitions := 0
	client, err := mise.NewClient(func(ctx context.Context) (string, error) {
		acquisitions++

		return downloader.Ensure(ctx)
	})
	if err != nil {
		t.Fatal(err)
	}

	service, err := NewService(storage, t.TempDir(), client)
	if err != nil {
		t.Fatal(err)
	}

	return service, &acquisitions, storage
}

// integrationStorage sits where Windows installations really live, so package
// paths meet the same 260-character limit as a contributor's. t.TempDir would
// add the test name to every path.
//
// Before adding a package or MCP server to these tests: on Windows, every
// executable that gets started needs a full path under 260 characters. With the
// longest Windows user name, 20 characters, that leaves 176 characters below
// the installation directory, counted from the backslash after its name.
// Data files may lie deeper, because mise and Node read them with long-path
// access. A package whose started executable lies deeper fails on Windows only,
// with a not-found error such as ENOENT that does not mention path length.
// Each test logs its longest installed path to help tell the two apart.
func integrationStorage(t *testing.T) string {
	t.Helper()

	if runtime.GOOS != "windows" {
		return t.TempDir()
	}

	storage, err := os.MkdirTemp(os.Getenv("LOCALAPPDATA"), "openlune")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		longest := ""
		_ = filepath.WalkDir(filepath.Join(storage, "installations"), func(name string, _ os.DirEntry, _ error) error {
			if len(name) > len(longest) {
				longest = name
			}

			return nil
		})
		t.Logf("longest installed path: %d characters, %d below storage %s: %s", len(longest), len(longest)-len(storage), storage, longest)

		if err := os.RemoveAll(storage); err != nil {
			t.Logf("remove integration storage: %v", err)
		}
	})

	return storage
}

// makeMiseUnavailable renames the acquired mise away. Windows can keep the
// directory of an executable that has just exited busy for a moment.
func makeMiseUnavailable(t *testing.T, storage string) {
	t.Helper()
	started := time.Now()

	for {
		err := os.Rename(filepath.Join(storage, "mise"), filepath.Join(storage, "mise.unavailable"))
		if err == nil {
			return
		}

		if runtime.GOOS != "windows" || time.Since(started) > 10*time.Second {
			t.Fatal(err)
		}

		time.Sleep(100 * time.Millisecond)
	}
}

func TestProvisionIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	service, acquisitions, storage := newIntegrationService(t)

	t.Setenv("MISE_DATA_DIR", "/must-not-load")
	t.Setenv("NODE_OPTIONS", "--require=/must-not-load.js")
	recipe := qualifiedRecipe()
	recipe.Tools = append(recipe.Tools, mise.ToolRequirement{
		Tool:           "python",
		VersionRequest: "3.13.9",
	})

	// Disable Python bytecode writes for the recorded smoke recipe.
	recipe.Launch.Environment["PYTHONDONTWRITEBYTECODE"] = "1"
	installation, err := NewInstallation(recipe)
	if err != nil {
		t.Fatal(err)
	}

	recordPath, err := service.Install(ctx, installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"node", "python"} {
		if err := service.PrepareCommand(ctx, recordPath, name); err != nil {
			t.Fatal(err)
		}
	}

	// Discovery must be complete at installation time. Launch and reuse must
	// work even when the managed mise executable is no longer available.
	makeMiseUnavailable(t, storage)

	launch, err := loadSavedLaunch(ctx, recordPath)
	if err != nil {
		t.Fatal(err)
	}

	repository := t.TempDir()
	assertVersion := func(executable string, arguments []string, expected string) {
		t.Helper()
		command, err := processcommand.CommandContext(ctx, repository, executable, arguments...)
		if err != nil {
			t.Fatal(err)
		}
		command.Env = launch.Environment
		output, err := command.CombinedOutput()
		if err != nil || strings.TrimSpace(string(output)) != expected {
			t.Fatalf("version expected %s: %s, %v", expected, output, err)
		}

		t.Logf("observed %s", strings.TrimSpace(string(output)))
	}
	assertVersion(launch.Command, []string{"--version"}, "1.6.0")

	var record launchRecord
	content, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}

	if err := json.Unmarshal(content, &record); err != nil {
		t.Fatal(err)
	}

	commands := make(map[string]Launch)
	for _, name := range []string{"node", "python"} {
		command, err := LoadCommand(ctx, recordPath, name, nil)
		if err != nil {
			t.Fatal(err)
		}
		commands[name] = command
	}
	assertVersion(commands["node"].Command, []string{"--version"}, "v24.22.3")
	assertVersion(commands["python"].Command, []string{"--version"}, "Python 3.13.9")
	assertVersion(commands["python"].Command, []string{"-c", "import fractions, http.server; print('imports succeeded')"}, "imports succeeded")
	if runtime.GOOS != "windows" {
		// This optional package's bundled Node layout is recorded only for Unix.
		// Command discovery and the protocol check below remain host-independent.
		assertVersion(filepath.Join(record.Directory, record.Requirements["npm:@colbymchenry/codegraph"], codegraphPlatformBundle(), "node"), []string{"--version"}, "v24.16.0")
	}

	performMCPHandshake(t, ctx, recordPath, repository)

	before := treeMetadata(t, storage)
	beforeAcquisitions := *acquisitions
	reused, err := service.Install(ctx, installation, nil)
	if err != nil || reused != recordPath || *acquisitions != beforeAcquisitions {
		t.Fatalf("unchanged reuse: %s, %v (mise acquisitions %d -> %d)", reused, err, beforeAcquisitions, *acquisitions)
	}

	if !reflect.DeepEqual(treeMetadata(t, storage), before) {
		t.Fatal("unchanged reuse changed storage")
	}

	paths, err := mise.InstallationPaths(record.Installations, record.Requirements, record.Installation.Recipe.Tools)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range paths {
		original := filepath.Join(record.Directory, name)
		hidden := original + ".hidden"
		if err := os.Rename(original, hidden); err != nil {
			t.Fatal(err)
		}

		_, launchErr := loadSavedLaunch(ctx, recordPath)
		restoreErr := os.Rename(hidden, original)
		if launchErr == nil || restoreErr != nil {
			t.Fatalf("missing %s launch=%v restore=%v", name, launchErr, restoreErr)
		}
	}

	if _, err := os.Stat(filepath.Join(record.Directory, "home/.codegraph/bundles")); !os.IsNotExist(err) {
		t.Fatalf("fallback cache created: %v", err)
	}

	entries, err := os.ReadDir(repository)
	if err != nil || len(entries) != 0 {
		t.Fatalf("MCP handshake changed repository: %v", err)
	}

	t.Log("fresh install; mise-discovered launcher/environment; initialize/tools/list and zero-write reuse with mise unavailable; missing installation roots rejected")
}

func TestNativeToolIntegration(t *testing.T) {
	service, acquisitions, storage := newIntegrationService(t)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	recipe := Recipe{
		Tools: []mise.ToolRequirement{
			{
				Tool:           "jq",
				VersionRequest: "1.8.1",
			},
		},
		Launch: LaunchSpec{
			Command:   "jq",
			Arguments: []string{"--version"},
		},
	}
	installation, err := NewInstallation(recipe)
	if err != nil {
		t.Fatal(err)
	}

	recordPath, err := service.Install(ctx, installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	makeMiseUnavailable(t, storage)

	var output, errorOutput bytes.Buffer

	if err := runSavedLaunch(ctx, recordPath, t.TempDir(), nil, &output, &errorOutput); err != nil || strings.TrimSpace(output.String()) != "jq-1.8.1" {
		t.Fatalf("native launch: output=%s, stderr=%s, err=%v", &output, &errorOutput, err)
	}

	before := treeMetadata(t, storage)
	beforeAcquisitions := *acquisitions
	if _, err := service.Install(ctx, installation, nil); err != nil || *acquisitions != beforeAcquisitions || !reflect.DeepEqual(treeMetadata(t, storage), before) {
		t.Fatalf("native unchanged reuse failed or performed work: %v", err)
	}

	t.Log("native jq 1.8.1; direct launch and unchanged reuse with mise unavailable; no runtime declared or queried")
}

func performMCPHandshake(t *testing.T, ctx context.Context, recordPath, repository string) {
	t.Helper()
	input, inputWriter := io.Pipe()
	output, outputWriter := io.Pipe()
	var errorOutput bytes.Buffer
	done := make(chan error, 1)

	go func() {
		err := runSavedLaunch(ctx, recordPath, repository, input, outputWriter, &errorOutput)
		input.CloseWithError(err)
		outputWriter.CloseWithError(err)
		done <- err
	}()
	defer inputWriter.Close()
	defer output.Close()
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	exchange := func(request string, expectedID float64) map[string]any {
		t.Helper()

		if _, err := io.WriteString(inputWriter, request+"\n"); err != nil {
			t.Fatal(err)
		}

		for scanner.Scan() {
			var response map[string]any

			if err := json.Unmarshal(scanner.Bytes(), &response); err != nil {
				t.Fatalf("non-JSON MCP output: %s", scanner.Bytes())
			}

			if response["id"] == expectedID {
				if response["error"] != nil || response["result"] == nil {
					t.Fatalf("MCP response: %v", response)
				}

				return response
			}
		}

		t.Fatalf("no MCP response %v: %v", expectedID, scanner.Err())

		return nil
	}
	response := exchange(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"openlune-qualification","version":"3b"}}}`, 1)
	if !strings.Contains(string(mustJSON(t, response)), `"version":"1.6.0"`) {
		t.Fatalf("unexpected server version: %v", response)
	}

	if _, err := io.WriteString(inputWriter, "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n"); err != nil {
		t.Fatal(err)
	}

	response = exchange(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`, 2)
	if !strings.Contains(string(mustJSON(t, response)), "codegraph_explore") {
		t.Fatalf("missing expected MCP tool: %v", response)
	}

	inputWriter.Close()

	if err := <-done; err != nil {
		t.Fatalf("MCP exit: %v: %s", err, &errorOutput)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	content, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	return content
}
