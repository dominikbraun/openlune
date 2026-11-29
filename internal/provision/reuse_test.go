package provision

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/processenv"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestOfflineReuseDoesNotRequireAcquisitionProvenance(t *testing.T) {
	t.Parallel()

	service, fixture := newTestService(t)
	installation := testInstallation(t, service)
	path, err := service.Install(t.Context(), installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	editRecord(t, filepath.Dir(path), func(record *launchRecord) {
		record.Installation.MiseVersion = ""
	})

	before := treeMetadata(t, service.storageDirectory)
	calls := fixture.calls
	fixture.DiscoveryError = "mise is unavailable"
	if reused, err := service.Install(t.Context(), installation, nil); err != nil || reused != path {
		t.Fatalf("reuse without provenance: %s %v", reused, err)
	}

	var output bytes.Buffer
	if err := runSavedLaunch(t.Context(), path, t.TempDir(), nil, &output, &output); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(output.String(), "serve\n--mcp\n") {
		t.Fatalf("saved launch lost arguments: %q", output.String())
	}

	if fixture.calls != calls || !reflect.DeepEqual(before, treeMetadata(t, service.storageDirectory)) {
		t.Fatal("reuse without provenance acquired mise or wrote files")
	}
}

func TestLaunchChangesReuseToolsAndSeparateSettings(t *testing.T) {
	t.Parallel()

	service, fixture := newTestService(t)
	installation := testInstallation(t, service)
	path, err := service.Install(t.Context(), installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	calls := fixture.calls
	changed, err := NewInstallation(installation.Recipe)
	if err != nil {
		t.Fatal(err)
	}

	changed.Recipe.Launch.Arguments = []string{"other", ""}
	changed.Recipe.Launch.Environment["MODE"] = "other"
	changed.MiseVersion = "later-mise"
	before := treeMetadata(t, service.storageDirectory)
	reused, err := service.Install(t.Context(), changed, nil)
	if err != nil || reused != path || calls != fixture.calls || !reflect.DeepEqual(before, treeMetadata(t, service.storageDirectory)) {
		t.Fatalf("launch change installed tools: %s %v", reused, err)
	}

	launch, err := LoadLaunchSpec(t.Context(), path, changed.Recipe.Launch)
	if err != nil || !slices.Equal(launch.Arguments, changed.Recipe.Launch.Arguments) || !slices.Contains(launch.Environment, "MODE=other") {
		t.Fatalf("changed launch = %+v, %v", launch, err)
	}

	original, err := LoadLaunchSpec(t.Context(), path, installation.Recipe.Launch)
	if err != nil || !slices.Equal(original.Arguments, installation.Recipe.Launch.Arguments) || slices.Contains(original.Environment, "MODE=other") {
		t.Fatalf("original launch changed: %+v %v", original, err)
	}
}

func TestInstallEnvironmentJoinsReuseIdentityWithoutResolvedValues(t *testing.T) {
	t.Parallel()

	const sentinel = "resolved-install-token-sentinel"
	service, fixture := newTestService(t)
	recipe := qualifiedRecipe()
	recipe.Environment = map[string]string{"NPM_CONFIG_REGISTRY": "https://npm.example.test"}
	recipe.EnvironmentFrom = map[string]spec.EnvironmentSources{"NPM_TOKEN": {"env:ACME_NPM_TOKEN", "secret:acme-npm"}}
	installation, err := NewInstallation(recipe)
	if err != nil {
		t.Fatal(err)
	}

	fixture.InstallEnvironment = map[string]string{
		"NPM_CONFIG_REGISTRY": "https://npm.example.test",
		"NPM_TOKEN":           sentinel,
	}
	path, err := service.Install(t.Context(), installation, map[string]string{"NPM_TOKEN": sentinel})
	if err != nil {
		t.Fatal(err)
	}

	toolsOnly, err := NewInstallation(qualifiedRecipe())
	if err != nil {
		t.Fatal(err)
	}

	if other, err := RecordPath(service.storageDirectory, toolsOnly); err != nil || other == path {
		t.Fatalf("install environment did not join the identity: %s %v", other, err)
	}

	err = filepath.WalkDir(service.storageDirectory, func(name string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		content, err := os.ReadFile(name)
		if err == nil && bytes.Contains(content, []byte(sentinel)) {
			t.Errorf("resolved install value saved in %s", name)
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	// A rotated credential reuses the installation without running mise.
	calls := fixture.calls
	if reused, err := service.Install(t.Context(), installation, map[string]string{"NPM_TOKEN": "rotated"}); err != nil || reused != path || fixture.calls != calls {
		t.Fatalf("resolved value change reinstalled: %s %v", reused, err)
	}

	for name, change := range map[string]func(*Recipe){
		"literal value":  func(recipe *Recipe) { recipe.Environment["NPM_CONFIG_REGISTRY"] = "https://mirror.example.test" },
		"literal key":    func(recipe *Recipe) { recipe.Environment["HTTPS_PROXY"] = "http://proxy.example.test" },
		"reference list": func(recipe *Recipe) { recipe.EnvironmentFrom["NPM_TOKEN"] = spec.EnvironmentSources{"secret:acme-npm"} },
		"reference name": func(recipe *Recipe) { recipe.EnvironmentFrom["NODE_AUTH_TOKEN"] = recipe.EnvironmentFrom["NPM_TOKEN"] },
	} {
		changed, err := NewInstallation(installation.Recipe)
		if err != nil {
			t.Fatal(err)
		}

		change(&changed.Recipe)
		fixture.InstallEnvironment = processenv.Values(changed.Recipe.Environment)
		calls := fixture.calls
		reinstalled, err := service.Install(t.Context(), changed, nil)
		if err != nil || reinstalled == path || fixture.calls != calls+1 {
			t.Fatalf("%s change reused the installation: %s %v", name, reinstalled, err)
		}
	}
}

func TestInstallEnvironmentIdentityFollowsHostKeyCase(t *testing.T) {
	t.Parallel()

	identity := func(environment map[string]string, sources map[string]spec.EnvironmentSources) string {
		t.Helper()
		recipe := qualifiedRecipe()
		recipe.Environment = environment
		recipe.EnvironmentFrom = sources
		installation, err := NewInstallation(recipe)
		if err != nil {
			t.Fatal(err)
		}

		identity, err := installation.Identity()
		if err != nil {
			t.Fatal(err)
		}

		return identity
	}

	upper := identity(map[string]string{"NPM_CONFIG_REGISTRY": "https://npm.example.test"}, map[string]spec.EnvironmentSources{"NPM_TOKEN": {"env:ACME_TOKEN", "secret:Acme"}})
	renamed := identity(map[string]string{"Npm_Config_Registry": "https://npm.example.test"}, map[string]spec.EnvironmentSources{"Npm_Token": {"env:acme_token", "secret:Acme"}})
	if (upper == renamed) != (runtime.GOOS == "windows") {
		t.Fatalf("case-only rename identity equal=%t on %s", upper == renamed, runtime.GOOS)
	}

	// Secret names are credential-store names, not environment keys.
	if upper == identity(map[string]string{"NPM_CONFIG_REGISTRY": "https://npm.example.test"}, map[string]spec.EnvironmentSources{"NPM_TOKEN": {"env:ACME_TOKEN", "secret:acme"}}) {
		t.Fatal("secret name case did not change the identity")
	}
}

func TestOfflineLaunchIgnoresDisposablePreparation(t *testing.T) {
	t.Parallel()

	service, fixture := newTestService(t)
	installation := testInstallation(t, service)
	path, err := service.Install(t.Context(), installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"cache", "state", "config", "system", "managed", "empty.toml"} {
		if err := os.RemoveAll(filepath.Join(filepath.Dir(path), name)); err != nil {
			t.Fatal(err)
		}
	}

	calls := fixture.calls
	before := treeMetadata(t, service.storageDirectory)
	if _, err := loadSavedLaunch(t.Context(), path); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Install(t.Context(), installation, nil); err != nil {
		t.Fatal(err)
	}

	if calls != fixture.calls || !reflect.DeepEqual(before, treeMetadata(t, service.storageDirectory)) {
		t.Fatal("offline reuse restored scaffolding or acquired mise")
	}

	command := filepath.Join(filepath.Dir(path), fixturePackage, "bin/initializer")
	writeTestFile(t, command, "#!/bin/sh\nexit 0\n", 0700)
	fixture.CommandPath = command
	if err := service.PrepareCommand(t.Context(), path, "initializer"); err != nil {
		t.Fatal(err)
	}

	if err := mise.CheckEnvironment(filepath.Dir(path), installation.Recipe.Tools); err != nil {
		t.Fatal(err)
	}
}

func TestAcquisitionFailureAndCancellationRetryWithoutInstallationState(t *testing.T) {
	t.Parallel()

	for _, canceled := range []bool{false, true} {
		t.Run(map[bool]string{false: "download failure", true: "cancellation"}[canceled], func(t *testing.T) {
			service, fixture := newTestService(t)
			installation := testInstallation(t, service)
			fail := true
			client, err := mise.NewClient(func(ctx context.Context) (string, error) {
				if fail {
					if canceled {
						return "", context.Canceled
					}

					return "", errors.New("download unavailable")
				}

				return fixture.acquire(ctx)
			})
			if err != nil {
				t.Fatal(err)
			}

			service.client = client
			if _, err := service.Install(t.Context(), installation, nil); err == nil {
				t.Fatal("acquisition succeeded")
			}

			path, err := RecordPath(service.storageDirectory, installation)
			if err != nil {
				t.Fatal(err)
			}

			if _, err := os.Lstat(filepath.Dir(path)); !os.IsNotExist(err) {
				t.Fatalf("acquisition left installation directory: %v", err)
			}

			fail = false
			if _, err := service.Install(t.Context(), installation, nil); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestConcurrentInstallLeavesRunningInstallationAlone(t *testing.T) {
	t.Parallel()

	service, fixture := newTestService(t)
	installation := testInstallation(t, service)

	var concurrent error

	// Acquisition runs inside the first Install, where a second apply would
	// otherwise see an unfinished installation and replace it.
	client, err := mise.NewClient(func(ctx context.Context) (string, error) {
		_, concurrent = service.Install(ctx, installation, nil)

		return fixture.acquire(ctx)
	})
	if err != nil {
		t.Fatal(err)
	}

	service.client = client

	path, err := service.Install(t.Context(), installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	if concurrent == nil || !strings.Contains(concurrent.Error(), "another openlune apply is installing into "+filepath.Dir(path)) || fixture.calls != 1 {
		t.Fatalf("concurrent install: %v calls=%d", concurrent, fixture.calls)
	}

	if reused, err := service.Install(t.Context(), installation, nil); err != nil || reused != path || fixture.calls != 1 {
		t.Fatalf("install after the lock was released: %s %v calls=%d", reused, err, fixture.calls)
	}
}

func TestCommandPreparationPreservesEditedScaffolding(t *testing.T) {
	t.Parallel()

	service, fixture := newTestService(t)
	installation := testInstallation(t, service)
	path, err := service.Install(t.Context(), installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	name := filepath.Join(filepath.Dir(path), "empty.toml")
	content := "[env]\nMODE = 'contributor edit'\n"
	writeTestFile(t, name, content, 0600)
	if _, err := loadSavedLaunch(t.Context(), path); err != nil {
		t.Fatal(err)
	}

	calls := fixture.calls
	if err := service.PrepareCommand(t.Context(), path, "initializer"); err == nil {
		t.Fatal("edited mise configuration was accepted for discovery")
	}

	saved, err := os.ReadFile(name)
	if err != nil || string(saved) != content || fixture.calls != calls {
		t.Fatal("command preparation overwrote edits or ran mise")
	}
}

func TestSelectedCommandDoesNotRequireOriginalExecutable(t *testing.T) {
	t.Parallel()

	service, fixture := newTestService(t)
	installation := testInstallation(t, service)
	path, err := service.Install(t.Context(), installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	secondCommand := filepath.Join(filepath.Dir(path), fixturePackage, "bin/second")
	writeTestFile(t, secondCommand, "#!/bin/sh\nexit 0\n", 0700)
	fixture.CommandPath = secondCommand
	if err := service.PrepareCommand(t.Context(), path, "second"); err != nil {
		t.Fatal(err)
	}

	firstCommand := filepath.Join(filepath.Dir(path), fixtureExecutablePath(installation.Recipe))
	if err := os.Remove(firstCommand); err != nil {
		t.Fatal(err)
	}

	second := installation.Recipe.clone()
	second.Launch.Command = "second"
	selected, err := NewInstallation(second)
	if err != nil {
		t.Fatal(err)
	}

	before := treeMetadata(t, service.storageDirectory)
	calls := fixture.calls
	if launch, err := LoadLaunchSpec(t.Context(), path, second.Launch); err != nil || launch.Command != secondCommand {
		t.Fatalf("second launch depends on unused original executable: %+v %v", launch, err)
	}

	if reused, err := service.Install(t.Context(), selected, nil); err != nil || reused != path {
		t.Fatalf("second command reuse: %s %v", reused, err)
	}

	if _, err := loadSavedLaunch(t.Context(), path); err == nil {
		t.Fatal("original launch accepted missing executable")
	}

	if fixture.calls != calls || !reflect.DeepEqual(before, treeMetadata(t, service.storageDirectory)) {
		t.Fatal("independent selected launch performed preparation")
	}
}

func TestCanceledInstallationEffectsRequireInspection(t *testing.T) {
	t.Parallel()

	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		effects := installationRecoveryError("/private/installations/example/launch.json", cause)
		if !errors.Is(effects, cause) || !strings.Contains(effects.Error(), "move that one directory elsewhere") {
			t.Fatalf("uncertain package effects omitted recovery: %v", effects)
		}
	}
}
