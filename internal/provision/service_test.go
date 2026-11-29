package provision

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"syscall"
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
	MissingFile        bool
	OutsidePath        bool
	DiscoveryError     string
	CommandPath        string
	Environment        map[string]string
	EmptyInstallations bool
	MissingRequirement bool
	// InstallEnvironment must reach mise install and no other mise command.
	InstallEnvironment map[string]string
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
	if err := writeExecutable(path, []byte(script), 0700); err != nil {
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
	home, err := filepath.Rel(root, os.Getenv("HOME"))
	if err != nil || filepath.IsLocal(home) || os.Getenv("MISE_DATA_DIR") != filepath.Join(root, "data") || os.Getenv("NODE_OPTIONS") != "" || os.Getenv("OPENLUNE_UNRELATED") != "" {
		t.Fatal("mise process inherited an uncontrolled environment")
	}

	for key, value := range fixture.InstallEnvironment {
		observed, exists := os.LookupEnv(key)
		if arguments[1] == "install" && observed != value || arguments[1] != "install" && exists {
			fmt.Fprintf(os.Stderr, "mise %s observed install environment %s=%q\n", arguments[1], key, observed)
			os.Exit(1)
		}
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
	case "install":
		if fixture.InstallError != "" {
			return nil, fmt.Errorf("%s", fixture.InstallError)
		}

		makeInstalledFixture(fixture.t, root, fixture.Recipe, fixture.ExtraTools)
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

	if mode&0100 != 0 {
		if err := writeExecutable(name, []byte(content), mode); err != nil {
			t.Fatal(err)
		}

		return
	}

	if err := os.WriteFile(name, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

// writeExecutable keeps parallel tests from starting a process while the file
// is open for writing. A child forked then inherits the descriptor, and Linux
// refuses to run the file with "text file busy" until that child has exec'd.
func writeExecutable(name string, content []byte, mode os.FileMode) error {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	return os.WriteFile(name, content, mode)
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
	requirePOSIXFixture(t, "fixture invokes a POSIX shell and installs shell executables")

	t.Helper()

	if err := mise.CheckPlatform(); err != nil {
		t.Skip(err)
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

	service, err := NewService(t.TempDir(), t.TempDir(), integration)
	if err != nil {
		t.Fatal(err)
	}

	return service, client
}

func testInstallation(t *testing.T, service *Service) Installation {
	t.Helper()
	installation, err := NewInstallation(qualifiedRecipe())
	if err != nil {
		t.Fatal(err)
	}
	return installation
}

func TestInstallReuseAndLaunch(t *testing.T) {
	service, client := newTestService(t)
	t.Setenv("MISE_DATA_DIR", "/personal/mise")
	t.Setenv("OPENLUNE_UNRELATED", "must-not-load")
	t.Setenv("NODE_OPTIONS", "--require=/personal/code.js")
	ctx := context.Background()
	installation := testInstallation(t, service)

	recordPath, err := service.Install(ctx, installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	before := treeMetadata(t, service.storageDirectory)
	operations := client.calls
	reused, err := service.Install(ctx, installation, nil)
	if err != nil || reused != recordPath || client.calls != operations {
		t.Fatalf("unchanged reuse ran mise or failed: %s, %v", reused, err)
	}

	if after := treeMetadata(t, service.storageDirectory); !reflect.DeepEqual(after, before) {
		t.Fatal("unchanged reuse wrote files")
	}

	var output, errorOutput bytes.Buffer

	if err := runSavedLaunch(ctx, recordPath, t.TempDir(), strings.NewReader("stdio request\n"), &output, &errorOutput); err != nil {
		t.Fatalf("launch: %v: %s", err, &errorOutput)
	}

	record, err := loadRecord(ctx, recordPath)
	if err != nil {
		t.Fatal(err)
	}

	// Tools that refuse a root containing HOME must accept the repository root.
	if filepath.Dir(record.Home) != service.homeStorage {
		t.Fatalf("managed HOME %s is not in home storage %s", record.Home, service.homeStorage)
	}

	if !strings.Contains(output.String(), record.Home+"\nunset\nunset\n") || !strings.Contains(output.String(), "serve\n--mcp\nstdio request\n") {
		t.Fatalf("unexpected launch environment/arguments/stdio: %s", &output)
	}

	if client.calls != operations {
		t.Fatal("launch invoked mise")
	}

	// Reinstalling after moving an installation aside must not reuse its tool state.
	if err := os.Rename(filepath.Dir(recordPath), filepath.Dir(recordPath)+"-aside"); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Install(ctx, installation, nil); err != nil {
		t.Fatal(err)
	}

	reinstalled, err := loadRecord(ctx, recordPath)
	if err != nil || reinstalled.Home == record.Home {
		t.Fatalf("reinstallation reused managed HOME %s: %v", record.Home, err)
	}
}

func treeMetadata(t *testing.T, directory string) map[string]string {
	t.Helper()
	metadata := make(map[string]string)
	err := filepath.WalkDir(directory, func(name string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		// Windows directory listings can lag behind an entry's own metadata.
		info, err := os.Lstat(name)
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
	t.Parallel()

	for _, test := range []struct {
		name        string
		mutate      func(*testing.T, string)
		decodeError bool
	}{
		{
			name: "missing installation root",
			mutate: func(t *testing.T, directory string) {
				if err := os.RemoveAll(filepath.Join(directory, fixtureNode)); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "redirected installation root",
			mutate: func(t *testing.T, directory string) {
				root := filepath.Join(directory, fixtureNode)
				if err := os.Rename(root, root+".moved"); err != nil {
					t.Fatal(err)
				}

				if err := os.Symlink(root+".moved", root); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "missing executable",
			mutate: func(t *testing.T, directory string) {
				mustRemove(t, filepath.Join(directory, fixtureExecutablePath(qualifiedRecipe())))
			},
		},
		{
			name: "executable permissions",
			mutate: func(t *testing.T, directory string) {
				if err := os.Chmod(filepath.Join(directory, fixtureExecutablePath(qualifiedRecipe())), 0600); err != nil {
					t.Fatal(err)
				}
			},
		},

		{
			name: "unknown record version",
			mutate: func(t *testing.T, directory string) {
				editRecord(t, directory, func(record *launchRecord) { record.FormatVersion++ })
			},
			decodeError: true,
		},
		{
			name: "unknown installation version",
			mutate: func(t *testing.T, directory string) {
				editRecord(t, directory, func(record *launchRecord) { record.Installation.FormatVersion++ })
			},
			decodeError: true,
		},
		{
			name: "malformed record",
			mutate: func(t *testing.T, directory string) {
				writeTestFile(t, filepath.Join(directory, "launch.json"), "{", 0600)
			},
			decodeError: true,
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
			name: "redirected fake home",
			mutate: func(t *testing.T, directory string) {
				t.Helper()
				var name string
				editRecord(t, directory, func(record *launchRecord) { name = record.Home })
				if err := os.Rename(name, name+"-original"); err != nil {
					t.Fatal(err)
				}

				if err := os.Symlink(t.TempDir(), name); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			service, client := newTestService(t)
			installation := testInstallation(t, service)
			recordPath, err := service.Install(context.Background(), installation, nil)
			if err != nil {
				t.Fatal(err)
			}

			test.mutate(t, filepath.Dir(recordPath))
			before := treeMetadata(t, service.storageDirectory)
			operations := client.calls
			var output bytes.Buffer

			if err := runSavedLaunch(context.Background(), recordPath, t.TempDir(), nil, &output, &output); err == nil || test.decodeError && !strings.HasPrefix(err.Error(), "decode "+recordPath+":") {
				t.Fatalf("invalid installation launch: %v", err)
			}

			if _, err := service.Install(context.Background(), installation, nil); err == nil || test.decodeError && !strings.Contains(err.Error(), "decode "+recordPath+":") {
				t.Fatalf("invalid installation reuse: %v", err)
			}

			if output.Len() != 0 || client.calls != operations || !reflect.DeepEqual(treeMetadata(t, service.storageDirectory), before) {
				t.Fatal("invalid launch or reuse executed code or wrote files")
			}
		})
	}
}

func TestStorageSymlinksAndIncompleteInstallationsFail(t *testing.T) {
	t.Parallel()

	for _, redirect := range []string{"storage", "installations", "installation", "record"} {
		t.Run(redirect, func(t *testing.T) {
			t.Parallel()

			service, client := newTestService(t)
			installation := testInstallation(t, service)
			identity, err := installation.Identity()
			if err != nil {
				t.Fatal(err)
			}

			name := service.storageDirectory
			switch redirect {
			case "installations":
				name = filepath.Join(name, redirect)
			case "installation", "record":
				if _, err := service.Install(context.Background(), installation, nil); err != nil {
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
			_, err = service.Install(context.Background(), installation, nil)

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
		t.Parallel()

		service, client := newTestService(t)
		installation := testInstallation(t, service)
		client.InstallError = "interrupted install"

		if _, err := service.Install(context.Background(), installation, nil); err == nil {
			t.Fatal("failed installation succeeded")
		}

		client.InstallError = ""

		recordPath, err := RecordPath(service.storageDirectory, installation)
		if err != nil {
			t.Fatal(err)
		}

		leftover := filepath.Join(filepath.Dir(recordPath), "leftover")
		writeTestFile(t, leftover, "partial", 0600)

		if err := runSavedLaunch(context.Background(), recordPath, t.TempDir(), nil, io.Discard, io.Discard); !errors.Is(err, ErrInstallationUnfinished) || !strings.Contains(err.Error(), filepath.Dir(recordPath)) {
			t.Fatalf("unfinished installation launch: %v", err)
		}

		// A removed record leaves the same state as an interrupted installation.
		for range 2 {
			reinstalled, err := service.Install(context.Background(), installation, nil)
			if err != nil {
				t.Fatalf("unfinished installation was not replaced: %v", err)
			}

			if _, err := os.Lstat(leftover); !os.IsNotExist(err) {
				t.Fatalf("unfinished installation files survived: %v", err)
			}

			if _, err := LoadLaunchSpec(context.Background(), reinstalled, installation.Recipe.Launch); err != nil {
				t.Fatal(err)
			}

			mustRemove(t, reinstalled)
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
	t.Parallel()

	for _, failure := range []string{"install", "missing bin", "outside path", "canceled"} {
		t.Run(failure, func(t *testing.T) {
			t.Parallel()

			service, client := newTestService(t)
			installation := testInstallation(t, service)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			switch failure {
			case "install":
				client.InstallError = "broken package"
			case "missing bin":
				client.MissingFile = true
			case "outside path":
				client.OutsidePath = true
			case "canceled":
				cancel()
			}

			if _, err := service.Install(ctx, installation, nil); err == nil {
				t.Fatal("installation unexpectedly succeeded")
			}

			identity, err := installation.Identity()
			if err != nil {
				t.Fatal(err)
			}

			if _, err := os.Stat(filepath.Join(service.storageDirectory, "installations", identity, "launch.json")); !os.IsNotExist(err) {
				t.Fatalf("failure published a launch record: %v", err)
			}
		})
	}
}

func TestInstallErrorsRedactResolvedValues(t *testing.T) {
	t.Parallel()

	const secret = "resolved-install-token"
	service, fixture := newTestService(t)
	installation := testInstallation(t, service)
	fixture.InstallError = "npm ERR! token " + secret + " rejected by https://npm.example.test"
	resolved := map[string]string{
		"NPM_TOKEN":   secret,
		"TOKEN_SCOPE": "resolved",
		"EMPTY":       "",
	}

	_, err := service.Install(t.Context(), installation, resolved)
	if err == nil || !strings.Contains(err.Error(), "npm ERR! token [redacted] rejected by https://npm.example.test") {
		t.Fatalf("install error exposed a resolved value: %v", err)
	}
}

func TestRunLaunchReportsServerExitStatus(t *testing.T) {
	t.Parallel()
	requirePOSIXFixture(t, "fixture uses /bin/sh")

	launch := Launch{
		Command:   "/bin/sh",
		Arguments: []string{"-c", "exit 3"},
	}

	var exitError *exec.ExitError

	err := RunLaunch(context.Background(), launch, t.TempDir(), nil, io.Discard, io.Discard)
	if !errors.As(err, &exitError) || exitError.ExitCode() != 3 {
		t.Fatalf("server exit status was not reported: %v", err)
	}
}

func runSavedLaunch(ctx context.Context, recordPath, repositoryRoot string, input io.Reader, output, errorOutput io.Writer) error {
	launch, err := loadSavedLaunch(ctx, recordPath)
	if err != nil {
		return err
	}

	return RunLaunch(ctx, launch, repositoryRoot, input, output, errorOutput)
}

func loadSavedLaunch(ctx context.Context, recordPath string) (Launch, error) {
	record, err := loadRecord(ctx, recordPath)
	if err != nil {
		return Launch{}, err
	}

	return record.appliedLaunch()
}

func requirePOSIXFixture(t *testing.T, reason string) {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip(reason)
	}
}
