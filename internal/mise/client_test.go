package mise

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type recipeFixture struct {
	Tools  []ToolRequirement
	Launch launchFixture
}

type launchFixture struct {
	Command     string
	Arguments   []string
	Environment map[string]string
}

func testRecipe() recipeFixture {
	return recipeFixture{
		Tools: []ToolRequirement{
			{
				Tool:           "node",
				VersionRequest: "24.22.3",
			},
			{
				Tool:           "npm:@colbymchenry/codegraph",
				VersionRequest: "1.6.0",
			},
		},
		Launch: launchFixture{
			Command:     "codegraph",
			Arguments:   []string{"serve", "--mcp"},
			Environment: map[string]string{"CODEGRAPH_NO_DOWNLOAD": "1"},
		},
	}
}

type fakeAcquirer struct {
	calls int
	err   error
}

func (acquirer *fakeAcquirer) Ensure(context.Context) (string, error) {
	acquirer.calls++

	return "/managed/mise", acquirer.err
}

type fakeCommands struct {
	t                 *testing.T
	recipe            recipeFixture
	extraTools        []ToolRequirement
	calls             [][]string
	installErr        error
	editLock          bool
	addSidecar        bool
	editConfiguration bool
	outsidePath       bool
	discoveryErr      error
	environmentOutput []byte
	listingOutput     []byte
	noSidecars        bool
	nativeFiles       map[string][]byte
}

func (runner *fakeCommands) Run(_ context.Context, executable, directory string, arguments ...string) ([]byte, error) {
	runner.t.Helper()
	runner.calls = append(runner.calls, append([]string(nil), arguments...))
	root := directory
	directory = filepath.Join(directory, "managed")

	if executable != "/managed/mise" {
		runner.t.Fatal("mise did not receive the explicit executable")
	}

	configured, err := os.ReadFile(filepath.Join(directory, "openlune.mise.toml"))
	if err != nil || string(configured) != configuration(runner.recipe.Tools) {
		runner.t.Fatalf("mise did not receive the declared tools: %s, %v", configured, err)
	}

	switch arguments[0] {
	case "lock":
		for _, name := range fixtureNativeLockPaths(runner.recipe) {
			if runner.noSidecars && name != "mise.lock" {
				continue
			}

			writeTestFile(runner.t, filepath.Join(directory, name), "native "+name, 0600)
		}
		for name, content := range runner.nativeFiles {
			writeTestFile(runner.t, filepath.Join(directory, name), string(content), 0600)
		}
	case "install":
		if !reflect.DeepEqual(arguments, []string{"install", "--locked"}) {
			runner.t.Fatal(arguments)
		}

		if runner.installErr != nil {
			return nil, runner.installErr
		}

		makeInstalledFixture(runner.t, root, runner.recipe, runner.extraTools)

		if runner.editLock {
			writeTestFile(runner.t, filepath.Join(directory, "mise.lock"), "changed", 0600)
		}

		if runner.addSidecar {
			writeTestFile(runner.t, filepath.Join(directory, ".mise/locks/new/dependency.lock"), "new resolution", 0600)
		}

	case "ls":
		if runner.listingOutput != nil {
			return runner.listingOutput, nil
		}

		tools := make(map[string][]map[string]any)

		for _, requirement := range append(slices.Clone(runner.recipe.Tools), runner.extraTools...) {
			tools[requirement.Tool] = []map[string]any{{
				"version":          "resolved-" + requirement.VersionRequest,
				"install_path":     filepath.Join(root, fixtureInstallPath(requirement)),
				"installed":        true,
				"active":           true,
				"backend_specific": "upstream metadata is permitted",
			}}
		}

		return json.Marshal(tools)
	case "where":
		if runner.outsidePath {
			return []byte("/outside/install\n"), nil
		}

		for _, requirement := range runner.recipe.Tools {
			if arguments[1] == requirement.Tool {
				return []byte(filepath.Join(root, fixtureInstallPath(requirement)) + "\n"), nil
			}
		}

		runner.t.Fatalf("unexpected tool discovery: %v", arguments)
	case "which":
		if arguments[1] != runner.recipe.Launch.Command {
			runner.t.Fatalf("unexpected executable discovery: %v", arguments)
		}

		if runner.discoveryErr != nil {
			return nil, runner.discoveryErr
		}

		return []byte(filepath.Join(root, fixtureExecutablePath(runner.recipe)) + "\n"), nil
	case "env":
		if runner.editConfiguration {
			writeTestFile(runner.t, filepath.Join(root, "empty.toml"), "changed after discovery", 0600)
		}

		if !reflect.DeepEqual(arguments, []string{"env", "--json"}) {
			runner.t.Fatal(arguments)
		}

		if runner.environmentOutput != nil {
			return runner.environmentOutput, nil
		}

		return json.Marshal(map[string]string{
			"PATH": fixturePath(root, append(slices.Clone(runner.recipe.Tools), runner.extraTools...)),
		})
	default:
		runner.t.Fatalf("unexpected mise operation %v", arguments)
	}

	return nil, nil
}

func writeTestFile(t *testing.T, name, content string, mode os.FileMode) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(name, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func fixtureNativeLockPaths(recipe recipeFixture) []string {
	paths := []string{"mise.lock"}

	for _, requirement := range recipe.Tools {
		paths = append(paths, ".mise/locks/"+digest([]byte(requirement.Tool))+"/opaque.native")
	}

	return paths
}

func fixtureInstallPath(requirement ToolRequirement) string {
	return "data/installs/" + digest([]byte(requirement.Tool))[:16] + "/" + digest([]byte(requirement.VersionRequest))[:16]
}

func fixtureExecutablePath(recipe recipeFixture) string {
	return fixtureInstallPath(recipe.Tools[len(recipe.Tools)-1]) + "/bin/" + recipe.Launch.Command
}

func fixturePath(directory string, tools []ToolRequirement) string {
	paths := make([]string, 0, len(tools)+4)

	for _, requirement := range tools {
		paths = append(paths, filepath.Join(directory, fixtureInstallPath(requirement), "bin"))
	}

	paths = append(paths, "/usr/bin", "/bin", "/usr/sbin", "/sbin")

	return strings.Join(paths, string(os.PathListSeparator))
}

func makeInstalledFixture(t *testing.T, directory string, recipe recipeFixture, extraTools []ToolRequirement) {
	t.Helper()

	for _, requirement := range append(slices.Clone(recipe.Tools), extraTools...) {
		writeTestFile(t, filepath.Join(directory, fixtureInstallPath(requirement), "bin/tool"), "fixture executable", 0700)
	}

	writeTestFile(t, filepath.Join(directory, fixtureExecutablePath(recipe)), "fixture command", 0700)
}

func newTestClient(t *testing.T) (*Client, *fakeAcquirer, *fakeCommands, string) {
	t.Helper()

	if err := CheckPlatform(); err != nil {
		t.Skip(err)
	}
	acquirer := &fakeAcquirer{}
	runner := &fakeCommands{
		t:      t,
		recipe: testRecipe(),
	}
	client, err := NewClient(acquirer.Ensure)
	if err != nil {
		t.Fatal(err)
	}

	client.run = runner.Run
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	return client, acquirer, runner, directory
}

func TestClientResolveAndInstall(t *testing.T) {
	client, acquirer, runner, directory := newTestClient(t)
	t.Setenv("MISE_DATA_DIR", "/personal/mise")
	t.Setenv("NODE_OPTIONS", "--require=/personal/code.js")
	ctx := context.Background()
	lock, err := client.Resolve(ctx, directory, runner.recipe.Tools)
	if err != nil {
		t.Fatal(err)
	}

	// Install into fresh storage, as provisioning does for a resolved lock.
	installation, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	discovered, err := client.Install(ctx, installation, runner.recipe.Tools, lock, runner.recipe.Launch.Command)
	if err != nil {
		t.Fatal(err)
	}

	expected := [][]string{
		{"lock", "--platform", "macos-arm64"},
		{"install", "--locked"},
		{"ls", "--json"},
		{"where", "node"},
		{"where", "npm:@colbymchenry/codegraph"},
		{"which", "codegraph"},
		{"env", "--json"},
	}
	if !reflect.DeepEqual(runner.calls, expected) || acquirer.calls != 2 {
		t.Fatalf("unexpected mise operations: %v (acquisitions %d)", runner.calls, acquirer.calls)
	}

	if len(discovered.Installations) != 2 || len(discovered.Requirements) != 2 || discovered.Command != filepath.Join(installation, fixtureExecutablePath(runner.recipe)) {
		t.Fatalf("incomplete discovery: %+v", discovered)
	}

	calls, acquisitions := len(runner.calls), acquirer.calls
	if err := CheckEnvironment(installation, runner.recipe.Tools, lock); err != nil {
		t.Fatal(err)
	}

	environment, err := LaunchEnvironment(installation, discovered.Environment, runner.recipe.Launch.Environment)
	if err != nil || !slices.Contains(environment, "CODEGRAPH_NO_DOWNLOAD=1") {
		t.Fatalf("launch environment: %v, %v", environment, err)
	}

	if len(runner.calls) != calls || acquirer.calls != acquisitions {
		t.Fatal("read-only checks invoked mise")
	}
}

func TestClientInstallFailures(t *testing.T) {
	for _, failure := range []string{"acquisition", "install", "lock edit", "added sidecar", "configuration edit", "outside path", "discovery", "malformed listing", "uninstalled tool", "empty listing", "malformed environment", "missing PATH", "managed HOME", "canceled"} {
		t.Run(failure, func(t *testing.T) {
			client, acquirer, runner, directory := newTestClient(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			lock, err := client.Resolve(ctx, directory, runner.recipe.Tools)
			if err != nil {
				t.Fatal(err)
			}

			installation, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}

			switch failure {
			case "acquisition":
				acquirer.err = fmt.Errorf("unavailable mise")
			case "install":
				runner.installErr = fmt.Errorf("failed package")
			case "lock edit":
				runner.editLock = true
			case "added sidecar":
				runner.addSidecar = true
			case "configuration edit":
				runner.editConfiguration = true
			case "outside path":
				runner.outsidePath = true
			case "discovery":
				runner.discoveryErr = fmt.Errorf("missing command")
			case "malformed listing":
				runner.listingOutput = []byte(`{"broken":`)
			case "uninstalled tool":
				runner.listingOutput = []byte(`{"node":[{"version":"1","active":true,"installed":false}]}`)
			case "empty listing":
				runner.listingOutput = []byte(`{}`)
			case "malformed environment":
				runner.environmentOutput = []byte(`{"PATH":`)
			case "missing PATH":
				runner.environmentOutput = []byte(`{}`)
			case "managed HOME":
				runner.environmentOutput = []byte(`{"PATH":"/usr/bin:/bin","HOME":"/personal"}`)
			case "canceled":
				cancel()
			}

			if _, err := client.Install(ctx, installation, runner.recipe.Tools, lock, runner.recipe.Launch.Command); err == nil {
				t.Fatal("invalid mise operation succeeded")
			}

			if _, err := os.Stat(filepath.Join(installation, "launch.json")); !os.IsNotExist(err) {
				t.Fatal("mise integration published an OpenLune launch record")
			}
		})
	}
}

func TestClientRejectsInvalidRequestsBeforeEffects(t *testing.T) {
	client, acquirer, runner, directory := newTestClient(t)
	if _, err := NewClient(nil); err == nil {
		t.Fatal("nil acquirer accepted")
	}

	for _, tools := range [][]ToolRequirement{nil, {{Tool: "node"}}, {{Tool: "node", VersionRequest: "1"}, {Tool: "node", VersionRequest: "2"}}} {
		if _, err := client.Resolve(context.Background(), directory, tools); err == nil {
			t.Fatal("invalid tools accepted")
		}
	}

	if _, err := client.Resolve(context.Background(), "relative", runner.recipe.Tools); err == nil {
		t.Fatal("relative environment accepted")
	}

	if acquirer.calls != 0 || len(runner.calls) != 0 {
		t.Fatal("invalid request acquired or executed mise")
	}
}
func TestToolSelectorsAreEncodedLiterally(t *testing.T) {
	requirement := ToolRequirement{
		Tool:           `future:owner/tool[option="value"]`,
		VersionRequest: "revision\n[env]\nKEY=unexpected",
	}
	tools := []ToolRequirement{requirement}
	if err := ValidateTools(tools); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(configuration(tools), "\n")
	if len(lines) != 3 {
		t.Fatal("tool input injected extra TOML lines")
	}

	key, value, ok := strings.Cut(lines[1], " = ")
	if !ok {
		t.Fatal("missing tools-table entry")
	}

	var decodedKey, decodedValue string

	if err := json.Unmarshal([]byte(key), &decodedKey); err != nil {
		t.Fatal(err)
	}

	if err := json.Unmarshal([]byte(value), &decodedValue); err != nil {
		t.Fatal(err)
	}

	if decodedKey != requirement.Tool || decodedValue != requirement.VersionRequest {
		t.Fatal("OpenLune interpreted a mise selector/version request")
	}
}

func TestClientForwardsDynamicTools(t *testing.T) {
	manyTools := make([]ToolRequirement, 0, 20)

	for index := range 20 {
		manyTools = append(manyTools, ToolRequirement{
			Tool:           fmt.Sprintf("future:tool-%d", index),
			VersionRequest: "revision/tag-with-non-semver-syntax",
		})
	}

	for _, test := range []struct {
		name  string
		tools []ToolRequirement
	}{
		{
			name:  "native",
			tools: []ToolRequirement{{Tool: "github:example/server", VersionRequest: "v7"}},
		},
		{
			name: "python and package",
			tools: []ToolRequirement{
				{Tool: "python", VersionRequest: "3.13"},
				{Tool: "uv", VersionRequest: "latest"},
				{Tool: "pypi:example-server", VersionRequest: "~=2.0"},
			},
		},
		{
			name:  "many tools",
			tools: manyTools,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, _, runner, directory := newTestClient(t)
			runner.recipe = recipeFixture{
				Tools:  test.tools,
				Launch: launchFixture{Command: "server"},
			}
			runner.extraTools = []ToolRequirement{{Tool: "installer-helper", VersionRequest: "upstream-selected"}}
			lock, err := client.Resolve(context.Background(), directory, test.tools)
			if err != nil {
				t.Fatal(err)
			}

			installation, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}

			discovered, err := client.Install(context.Background(), installation, test.tools, lock, "server")
			if err != nil {
				t.Fatal(err)
			}

			if len(discovered.Installations) != len(test.tools)+1 || len(discovered.Requirements) != len(test.tools) {
				t.Fatalf("tools or mise's installer dependency were lost: %+v", discovered)
			}

			var requested []string

			for _, arguments := range runner.calls {
				if arguments[0] == "where" {
					requested = append(requested, arguments[1])
				}
			}

			for index, tool := range test.tools {
				if requested[index] != tool.Tool {
					t.Fatal("original selectors or tool order changed")
				}
			}
		})
	}
}

func TestClientCollectsOpaqueOptionalLocks(t *testing.T) {
	for _, withSidecars := range []bool{false, true} {
		t.Run(fmt.Sprint(withSidecars), func(t *testing.T) {
			client, _, runner, directory := newTestClient(t)
			runner.noSidecars = true
			content := []byte{0, 0xff, 0x80, '\n'}

			if withSidecars {
				runner.nativeFiles = map[string][]byte{".mise/locks/future-tool/native.bin": content}
			}

			lock, err := client.Resolve(context.Background(), directory, runner.recipe.Tools)
			if err != nil {
				t.Fatal(err)
			}

			if withSidecars {
				if len(lock.NativeFiles) != 2 || !slices.Equal(lock.NativeFiles[0].Content, content) {
					t.Fatal("binary sidecar bytes changed")
				}
			} else if len(lock.NativeFiles) != 1 || lock.NativeFiles[0].Path != "mise.lock" {
				t.Fatal("tools without sidecars require only mise.lock")
			}
		})
	}
}
