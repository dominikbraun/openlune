package provision

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/mise"
)

func qualifiedRecipe() Recipe {
	return Recipe{
		Tools: []mise.ToolRequirement{
			{
				Tool:           "node",
				VersionRequest: "24.22.3",
			},
			{
				Tool:           "npm:@colbymchenry/codegraph",
				VersionRequest: "1.6.0",
			},
		},
		Launch: LaunchSpec{
			Command:     "codegraph",
			Arguments:   []string{"serve", "--mcp"},
			Environment: map[string]string{"CODEGRAPH_NO_DOWNLOAD": "1"},
		},
	}
}

// fakeMiseProcess supplies an offline executable to the real mise.Client.
// The test binary handles its commands in a child process. Only acquisition is
// counted here; launch and reuse must never request an executable.
type fakeMiseProcess struct {
	t                  *testing.T
	calls              int
	fixtureDirectory   string
	Recipe             Recipe
	ExtraTools         []mise.ToolRequirement
	InstallError       string
	EditLock           bool
	MissingFile        bool
	OutsidePath        bool
	DiscoveryError     string
	CommandPath        string
	Environment        map[string]string
	EmptyInstallations bool
	MissingRequirement bool
	NoSidecars         bool
}

func (fixture *fakeMiseProcess) acquire(context.Context) (string, error) {
	fixture.t.Helper()
	fixture.calls++
	content, err := json.Marshal(fixture)
	if err != nil {
		return "", err
	}

	scenarioPath := filepath.Join(fixture.fixtureDirectory, "scenario.json")
	if err := os.WriteFile(scenarioPath, content, 0600); err != nil {
		return "", err
	}

	executable, err := os.Executable()
	if err != nil {
		return "", err
	}

	// Quote paths as shell literals; neither the shell nor Go interprets tool args.
	executable = strings.ReplaceAll(executable, "'", "'\\''")
	scenarioPath = strings.ReplaceAll(scenarioPath, "'", "'\\''")
	script := fmt.Sprintf("#!/bin/sh\nexec '%s' -test.run='^TestMiseHelperProcess$' -- '%s' \"$@\"\n", executable, scenarioPath)
	path := filepath.Join(fixture.fixtureDirectory, "mise")
	if err := os.WriteFile(path, []byte(script), 0700); err != nil {
		return "", err
	}

	return path, nil
}

// TestMiseHelperProcess runs only when the fixture executable invokes it.
// Exit directly so the test runner does not append its own output to mise JSON.
func TestMiseHelperProcess(t *testing.T) {
	separator := slices.Index(os.Args, "--")
	if separator < 0 {
		return
	}

	arguments := os.Args[separator+1:]
	if len(arguments) < 2 {
		t.Fatal("missing mise fixture or command")
	}

	content, err := os.ReadFile(arguments[0])
	if err != nil {
		t.Fatal(err)
	}

	fixture := fakeMiseProcess{t: t}
	if err := json.Unmarshal(content, &fixture); err != nil {
		t.Fatal(err)
	}

	directory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	root := filepath.Dir(directory)
	if os.Getenv("HOME") != filepath.Join(root, "home") || os.Getenv("MISE_DATA_DIR") != filepath.Join(root, "data") || os.Getenv("NODE_OPTIONS") != "" || os.Getenv("OPENLUNE_UNRELATED") != "" {
		t.Fatal("mise process inherited an uncontrolled environment")
	}

	output, err := fixture.run(directory, arguments[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if _, err := os.Stdout.Write(output); err != nil {
		t.Fatal(err)
	}

	os.Exit(0)
}

func (fixture *fakeMiseProcess) run(directory string, arguments []string) ([]byte, error) {
	root := filepath.Dir(directory)

	switch arguments[0] {
	case "lock":
		for _, name := range fixtureNativeLockPaths(fixture.Recipe) {
			if fixture.NoSidecars && name != "mise.lock" {
				continue
			}

			writeTestFile(fixture.t, filepath.Join(directory, name), "native "+name, 0600)
		}
	case "install":
		if fixture.InstallError != "" {
			return nil, fmt.Errorf("%s", fixture.InstallError)
		}

		makeInstalledFixture(fixture.t, root, fixture.Recipe, fixture.ExtraTools)
		if fixture.EditLock {
			writeTestFile(fixture.t, filepath.Join(directory, "mise.lock"), "changed", 0600)
		}

		if fixture.MissingFile {
			mustRemove(fixture.t, filepath.Join(root, fixtureExecutablePath(fixture.Recipe)))
		}
	case "ls":
		tools := make(map[string][]map[string]any)
		if !fixture.EmptyInstallations {
			for _, tool := range append(slices.Clone(fixture.Recipe.Tools), fixture.ExtraTools...) {
				tools[tool.Tool] = []map[string]any{{
					"version":      "resolved-" + tool.VersionRequest,
					"install_path": filepath.Join(root, fixtureInstallPath(tool)),
					"installed":    true,
					"active":       true,
				}}
			}
		}

		return json.Marshal(tools)
	case "where":
		if fixture.OutsidePath {
			return []byte("/outside/install"), nil
		}

		if fixture.MissingRequirement {
			return []byte(filepath.Join(root, "data/unlisted")), nil
		}

		for _, tool := range fixture.Recipe.Tools {
			if arguments[1] == tool.Tool {
				return []byte(filepath.Join(root, fixtureInstallPath(tool))), nil
			}
		}

		return nil, fmt.Errorf("unknown tool %q", arguments[1])
	case "which":
		if fixture.DiscoveryError != "" {
			return nil, fmt.Errorf("%s", fixture.DiscoveryError)
		}

		if fixture.CommandPath != "" {
			return []byte(fixture.CommandPath), nil
		}

		return []byte(filepath.Join(root, fixtureExecutablePath(fixture.Recipe))), nil
	case "env":
		environment := fixture.Environment
		if environment == nil {
			environment = map[string]string{"PATH": fixturePath(root, append(slices.Clone(fixture.Recipe.Tools), fixture.ExtraTools...))}
		}

		return json.Marshal(environment)
	default:
		return nil, fmt.Errorf("unexpected mise command %v", arguments)
	}

	return nil, nil
}

const fixtureBundle = "node_modules/transitive-dependency"

var (
	fixtureNode    = fixtureInstallPath(qualifiedRecipe().Tools[0])
	fixturePackage = fixtureInstallPath(qualifiedRecipe().Tools[1])
)

func writeTestFile(t *testing.T, name, content string, mode os.FileMode) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(name, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func fixtureNativeLockPaths(recipe Recipe) []string {
	paths := []string{"mise.lock"}

	for _, requirement := range recipe.Tools {
		paths = append(paths, ".mise/locks/"+digest([]byte(requirement.Tool))+"/opaque.native")
	}

	return paths
}

func fixtureInstallPath(requirement mise.ToolRequirement) string {
	return "data/installs/" + digest([]byte(requirement.Tool))[:16] + "/" + digest([]byte(requirement.VersionRequest))[:16]
}

func fixtureExecutablePath(recipe Recipe) string {
	return fixtureInstallPath(recipe.Tools[len(recipe.Tools)-1]) + "/bin/" + recipe.Launch.Command
}

func fixturePath(directory string, tools []mise.ToolRequirement) string {
	paths := make([]string, 0, len(tools)+4)

	for _, requirement := range tools {
		paths = append(paths, filepath.Join(directory, fixtureInstallPath(requirement), "bin"))
	}

	paths = append(paths, "/usr/bin", "/bin", "/usr/sbin", "/sbin")

	return strings.Join(paths, string(os.PathListSeparator))
}

func makeInstalledFixture(t *testing.T, directory string, recipe Recipe, extraTools []mise.ToolRequirement) {
	t.Helper()

	for _, requirement := range append(slices.Clone(recipe.Tools), extraTools...) {
		name := "tool"

		if requirement.Tool == "node" {
			name = "node"
		}

		writeTestFile(t, filepath.Join(directory, fixtureInstallPath(requirement), "bin", name), "#!/bin/sh\nexit 0\n", 0700)
	}

	writeTestFile(t, filepath.Join(directory, fixtureExecutablePath(recipe)), "#!/bin/sh\nprintf '%s\n' \"$HOME\" \"${OPENLUNE_UNRELATED-unset}\" \"${NODE_OPTIONS-unset}\" \"$@\"\n/bin/cat\n", 0700)
	packageRoot := filepath.Join(directory, fixtureInstallPath(recipe.Tools[len(recipe.Tools)-1]))
	writeTestFile(t, filepath.Join(packageRoot, "node_modules/@colbymchenry/codegraph/package.json"), "fixture metadata", 0600)
	writeTestFile(t, filepath.Join(packageRoot, fixtureBundle, "node"), "bundled runtime", 0700)
	writeTestFile(t, filepath.Join(packageRoot, fixtureBundle, "lib/dist/bin/codegraph.js"), "application", 0600)

	if err := os.Symlink("codegraph.js", filepath.Join(packageRoot, fixtureBundle, "lib/dist/bin/link.js")); err != nil {
		t.Fatal(err)
	}
}

func newTestService(t *testing.T) (*Service, *fakeMiseProcess) {
	t.Helper()

	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("qualified platform is darwin/arm64")
	}

	client := &fakeMiseProcess{
		t:                t,
		Recipe:           qualifiedRecipe(),
		fixtureDirectory: t.TempDir(),
	}
	integration, err := mise.NewClient(client.acquire)
	if err != nil {
		t.Fatal(err)
	}

	service, err := NewService(t.TempDir(), integration)
	if err != nil {
		t.Fatal(err)
	}

	return service, client
}

func resolveTestLock(t *testing.T, service *Service) Lock {
	t.Helper()
	lock, err := service.Resolve(context.Background(), qualifiedRecipe())
	if err != nil {
		t.Fatal(err)
	}

	return lock
}

func TestResolveInstallReuseAndLaunch(t *testing.T) {
	service, client := newTestService(t)
	t.Setenv("MISE_DATA_DIR", "/personal/mise")
	t.Setenv("OPENLUNE_UNRELATED", "must-not-load")
	t.Setenv("NODE_OPTIONS", "--require=/personal/code.js")
	ctx := context.Background()
	lock := resolveTestLock(t, service)
	encoded, err := lock.Encode()
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := DecodeLock(encoded)
	if err != nil || !reflect.DeepEqual(decoded, lock) || bytes.Contains(encoded, []byte(service.storageDirectory)) {
		t.Fatalf("portable lock round trip: %v", err)
	}

	recordPath, err := service.Install(ctx, decoded)
	if err != nil {
		t.Fatal(err)
	}

	before := treeMetadata(t, service.storageDirectory)
	operations := client.calls
	reused, err := service.Install(ctx, decoded)
	if err != nil || reused != recordPath || client.calls != operations {
		t.Fatalf("unchanged reuse ran mise or failed: %s, %v", reused, err)
	}

	if after := treeMetadata(t, service.storageDirectory); !reflect.DeepEqual(after, before) {
		t.Fatal("unchanged reuse wrote files")
	}

	var output, errorOutput bytes.Buffer

	if err := Run(ctx, recordPath, t.TempDir(), strings.NewReader("stdio request\n"), &output, &errorOutput); err != nil {
		t.Fatalf("launch: %v: %s", err, &errorOutput)
	}

	if !strings.Contains(output.String(), filepath.Join(filepath.Dir(recordPath), "home")+"\nunset\nunset\n") || !strings.Contains(output.String(), "serve\n--mcp\nstdio request\n") {
		t.Fatalf("unexpected launch environment/arguments/stdio: %s", &output)
	}

	if client.calls != operations {
		t.Fatal("launch invoked mise")
	}
}

func treeMetadata(t *testing.T, directory string) map[string]string {
	t.Helper()
	metadata := make(map[string]string)
	err := filepath.WalkDir(directory, func(name string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}

		metadata[name] = fmt.Sprintf("%d:%d:%s", info.Size(), info.ModTime().UnixNano(), info.Mode())

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return metadata
}

func TestLaunchAndReuseFailWithoutExecution(t *testing.T) {
	for _, test := range []struct {
		name   string
		mutate func(*testing.T, string)
	}{
		{
			name: "missing launcher runtime",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				mustRemove(t, filepath.Join(directory, fixtureNode, "bin/node"))
			},
		},
		{
			name: "missing bundled runtime",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				mustRemove(t, filepath.Join(directory, fixturePackage, fixtureBundle, "node"))
			},
		},
		{
			name: "edited transitive dependency",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				writeTestFile(t, filepath.Join(directory, fixturePackage, fixtureBundle, "lib/dist/bin/codegraph.js"), "edited", 0600)
			},
		},
		{
			name: "extra injected dependency",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				writeTestFile(t, filepath.Join(directory, fixturePackage, "node_modules/injected.js"), "injected", 0600)
			},
		},
		{
			name: "changed npm bin metadata",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				writeTestFile(t, filepath.Join(directory, fixturePackage, "node_modules/@colbymchenry/codegraph/package.json"), `{}`, 0600)
			},
		},
		{
			name: "escaping dependency symlink",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				name := filepath.Join(directory, fixturePackage, fixtureBundle, "lib/dist/bin/link.js")
				mustRemove(t, name)

				if err := os.Symlink("/bin/sh", name); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "old launch record format",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				editRecord(t, directory, func(record *launchRecord) { record.FormatVersion = 1 })
			},
		},
		{
			name: "unmanaged recorded executable",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				editRecord(t, directory, func(record *launchRecord) { record.Command = "/bin/sh" })
			},
		},
		{
			name: "missing recorded discovery",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				editRecord(t, directory, func(record *launchRecord) { record.MiseEnvironment = nil })
			},
		},
		{
			name: "missing record",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				mustRemove(t, filepath.Join(directory, "launch.json"))
			},
		},
		{
			name: "changed environment",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				editRecord(t, directory, func(record *launchRecord) {
					record.Environment = append(record.Environment, "NODE_OPTIONS=--eval=bad")
				})
			},
		},
		{
			name: "extra native lock sidecar",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				writeTestFile(t, filepath.Join(directory, "managed/.mise/locks/new/dependency.lock"), "new resolution", 0600)
			},
		},
		{
			name: "changed controlled configuration",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				writeTestFile(t, filepath.Join(directory, "empty.toml"), "[env]\nNODE_OPTIONS = 'bad'\n", 0600)
			},
		},
		{
			name: "redirected fake home",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				name := filepath.Join(directory, "home")
				mustRemove(t, name)

				if err := os.Symlink(t.TempDir(), name); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "runtime no longer executable",
			mutate: func(t *testing.T, directory string) {
				t.Helper()

				if err := os.Chmod(filepath.Join(directory, fixtureNode, "bin/node"), 0600); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "empty inventory",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				editRecord(t, directory, func(record *launchRecord) { record.Files = nil })
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			service, client := newTestService(t)
			lock := resolveTestLock(t, service)
			recordPath, err := service.Install(context.Background(), lock)
			if err != nil {
				t.Fatal(err)
			}

			test.mutate(t, filepath.Dir(recordPath))
			before := treeMetadata(t, service.storageDirectory)
			operations := client.calls
			var output bytes.Buffer

			if err := Run(context.Background(), recordPath, t.TempDir(), nil, &output, &output); err == nil || !strings.Contains(err.Error(), "openlune apply") {
				t.Fatalf("invalid installation launch: %v", err)
			}

			if _, err := service.Install(context.Background(), lock); err == nil {
				t.Fatal("invalid installation silently reused/repaired")
			}

			if output.Len() != 0 || client.calls != operations || !reflect.DeepEqual(treeMetadata(t, service.storageDirectory), before) {
				t.Fatal("invalid launch or reuse executed code or wrote files")
			}
		})
	}
}

func TestStorageSymlinksAndIncompleteInstallationsFail(t *testing.T) {
	for _, redirect := range []string{"storage", "resolutions", "installations", "installation", "record"} {
		t.Run(redirect, func(t *testing.T) {
			service, client := newTestService(t)
			lock := resolveTestLock(t, service)
			identity, err := lock.identity()
			if err != nil {
				t.Fatal(err)
			}

			name := service.storageDirectory
			switch redirect {
			case "resolutions", "installations":
				name = filepath.Join(name, redirect)
			case "installation", "record":
				if _, err := service.Install(context.Background(), lock); err != nil {
					t.Fatal(err)
				}

				name = filepath.Join(name, "installations", identity)

				if redirect == "record" {
					name = filepath.Join(name, "launch.json")
				}
			}

			if err := os.RemoveAll(name); err != nil {
				t.Fatal(err)
			}

			target := t.TempDir()
			if err := os.Symlink(target, name); err != nil {
				t.Fatal(err)
			}

			operations := client.calls
			if redirect == "resolutions" {
				_, err = service.Resolve(context.Background(), qualifiedRecipe())
			} else {
				_, err = service.Install(context.Background(), lock)
			}

			if err == nil || client.calls != operations {
				t.Fatalf("symlink accepted or executed mise: %v", err)
			}

			entries, err := os.ReadDir(target)
			if err != nil || len(entries) != 0 {
				t.Fatalf("symlink target modified: %v", err)
			}
		})
	}

	t.Run("partial installation", func(t *testing.T) {
		service, client := newTestService(t)
		lock := resolveTestLock(t, service)
		client.InstallError = "interrupted install"

		if _, err := service.Install(context.Background(), lock); err == nil {
			t.Fatal("failed installation succeeded")
		}

		operations := client.calls
		client.InstallError = ""

		if _, err := service.Install(context.Background(), lock); err == nil || !strings.Contains(err.Error(), "incomplete") {
			t.Fatalf("partial installation automatically retried: %v", err)
		}

		if client.calls != operations {
			t.Fatal("partial installation reran package manager")
		}
	})
}

func mustRemove(t *testing.T, name string) {
	t.Helper()

	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
}

func editRecord(t *testing.T, directory string, edit func(*launchRecord)) {
	t.Helper()
	name := filepath.Join(directory, "launch.json")
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}

	var record launchRecord

	if err := json.Unmarshal(content, &record); err != nil {
		t.Fatal(err)
	}

	edit(&record)
	content, err = json.MarshalIndent(record, "", "  ")
	if err != nil {
		t.Fatal(err)
	}

	writeTestFile(t, name, string(content), 0600)
}

func TestInstallFailuresPublishNoLaunchRecord(t *testing.T) {
	for _, failure := range []string{"install", "lock edit", "missing bin", "outside path", "canceled"} {
		t.Run(failure, func(t *testing.T) {
			service, client := newTestService(t)
			lock := resolveTestLock(t, service)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			switch failure {
			case "install":
				client.InstallError = "broken package"
			case "lock edit":
				client.EditLock = true
			case "missing bin":
				client.MissingFile = true
			case "outside path":
				client.OutsidePath = true
			case "canceled":
				cancel()
			}

			if _, err := service.Install(ctx, lock); err == nil {
				t.Fatal("installation unexpectedly succeeded")
			}

			identity, err := lock.identity()
			if err != nil {
				t.Fatal(err)
			}

			if _, err := os.Stat(filepath.Join(service.storageDirectory, "installations", identity, "launch.json")); !os.IsNotExist(err) {
				t.Fatalf("failure published a launch record: %v", err)
			}
		})
	}
}

func TestRejectUnsupportedAndEditedLocks(t *testing.T) {
	service, client := newTestService(t)
	recipe := qualifiedRecipe()
	recipe.Tools[0].VersionRequest = ""

	if _, err := service.Resolve(context.Background(), recipe); err == nil || client.calls != 0 {
		t.Fatal("missing explicit runtime accepted or executed code")
	}

	lock := resolveTestLock(t, service)
	for _, mutate := range []func(*Lock){
		func(lock *Lock) { lock.FormatVersion++ },
		func(lock *Lock) { lock.Platform = "linux-x64" },
		func(lock *Lock) { lock.Recipe.Tools = nil },
		func(lock *Lock) { lock.NativeFiles = nil },
		func(lock *Lock) { lock.NativeFiles[0].Content = []byte("edited") },
		func(lock *Lock) { lock.NativeFiles[0].Path = "../escape" },
	} {
		changed := lock
		changed.NativeFiles = append([]mise.LockFile(nil), lock.NativeFiles...)
		mutate(&changed)
		before := client.calls

		if _, err := service.Install(context.Background(), changed); err == nil || client.calls != before {
			t.Fatal("invalid lock accepted")
		}
	}

	encoded, err := lock.Encode()
	if err != nil {
		t.Fatal(err)
	}

	for _, invalid := range [][]byte{
		append(append([]byte(nil), encoded...), []byte(" {}")...),
		bytes.Replace(encoded, []byte(`"version": 2`), []byte(`"unknown": true, "version": 2`), 1),
	} {
		if _, err := DecodeLock(invalid); err == nil {
			t.Fatal("malformed lock decoded")
		}
	}
}
