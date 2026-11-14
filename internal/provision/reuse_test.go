package provision

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/mise"
)

func TestOfflineReuseDoesNotRequireAcquisitionProvenance(t *testing.T) {
	for _, field := range []string{"mise version", "recipe revision", "both"} {
		t.Run(field, func(t *testing.T) {
			service, fixture := newTestService(t)
			installation := testInstallation(t, service)
			path, err := service.Install(t.Context(), installation)
			if err != nil {
				t.Fatal(err)
			}

			editRecord(t, filepath.Dir(path), func(record *launchRecord) {
				if field != "recipe revision" {
					record.Installation.MiseVersion = ""
				}

				if field != "mise version" {
					record.Installation.RecipeRevision = ""
				}
			})

			before := treeMetadata(t, service.storageDirectory)
			calls := fixture.calls
			fixture.DiscoveryError = "mise is unavailable"
			if reused, err := service.Install(t.Context(), installation); err != nil || reused != path {
				t.Fatalf("reuse without provenance: %s %v", reused, err)
			}

			var output bytes.Buffer
			if err := Run(t.Context(), path, t.TempDir(), nil, &output, &output); err != nil {
				t.Fatal(err)
			}

			if !strings.Contains(output.String(), "serve\n--mcp\n") {
				t.Fatalf("saved launch lost arguments: %q", output.String())
			}

			if fixture.calls != calls || !reflect.DeepEqual(before, treeMetadata(t, service.storageDirectory)) {
				t.Fatal("reuse without provenance acquired mise or wrote files")
			}
		})
	}
}

func TestOfflineReuseAcceptsEarlierDuplicatedLaunchSettings(t *testing.T) {
	service, fixture := newTestService(t)
	installation := testInstallation(t, service)
	path, err := service.Install(t.Context(), installation)
	if err != nil {
		t.Fatal(err)
	}

	launch, err := LoadLaunch(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}

	editRecord(t, filepath.Dir(path), func(record *launchRecord) {
		record.Arguments = launch.Arguments
		record.Environment = launch.Environment
	})

	before := treeMetadata(t, service.storageDirectory)
	calls := fixture.calls
	if reused, err := service.Install(t.Context(), installation); err != nil || reused != path {
		t.Fatalf("reuse earlier launch settings: %s %v", reused, err)
	}

	var output bytes.Buffer
	if err := Run(t.Context(), path, t.TempDir(), nil, &output, &output); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(output.String(), "serve\n--mcp\n") {
		t.Fatalf("earlier saved launch lost arguments: %q", output.String())
	}

	if fixture.calls != calls || !reflect.DeepEqual(before, treeMetadata(t, service.storageDirectory)) {
		t.Fatal("reuse of earlier launch settings acquired mise or wrote files")
	}
}

func TestLaunchChangesReuseToolsAndSeparateSettings(t *testing.T) {
	service, fixture := newTestService(t)
	installation := testInstallation(t, service)
	path, err := service.Install(t.Context(), installation)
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
	changed.RecipeRevision = "later-integration"
	changed.MiseVersion = "later-mise"
	before := treeMetadata(t, service.storageDirectory)
	reused, err := service.Install(t.Context(), changed)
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

func TestLegacyInstallationReuseKeepsProvenance(t *testing.T) {
	service, fixture := newTestService(t)
	legacy := testInstallation(t, service)
	legacy.FormatVersion = 1
	legacy.MiseVersion = "previous-mise"
	legacy.RecipeRevision = "previous-integration"
	path, err := service.Install(t.Context(), legacy)
	if err != nil {
		t.Fatal(err)
	}

	current, err := NewInstallation(legacy.Recipe)
	if err != nil {
		t.Fatal(err)
	}

	current.Recipe.Launch.Arguments = []string{"new argument"}
	before := treeMetadata(t, service.storageDirectory)
	calls := fixture.calls
	reused, err := service.Install(t.Context(), current)
	if err != nil || reused != path || calls != fixture.calls || !reflect.DeepEqual(before, treeMetadata(t, service.storageDirectory)) {
		t.Fatalf("legacy reuse changed installation: %s %v", reused, err)
	}
}

func TestOfflineLaunchIgnoresDisposablePreparation(t *testing.T) {
	service, fixture := newTestService(t)
	installation := testInstallation(t, service)
	path, err := service.Install(t.Context(), installation)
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
	if _, err := LoadLaunch(t.Context(), path); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Install(t.Context(), installation); err != nil {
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
			if _, err := service.Install(t.Context(), installation); err == nil {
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
			if _, err := service.Install(t.Context(), installation); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCommandPreparationPreservesEditedScaffolding(t *testing.T) {
	service, fixture := newTestService(t)
	installation := testInstallation(t, service)
	path, err := service.Install(t.Context(), installation)
	if err != nil {
		t.Fatal(err)
	}

	name := filepath.Join(filepath.Dir(path), "empty.toml")
	content := "[env]\nMODE = 'contributor edit'\n"
	writeTestFile(t, name, content, 0600)
	if _, err := LoadLaunch(t.Context(), path); err != nil {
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
	service, fixture := newTestService(t)
	installation := testInstallation(t, service)
	path, err := service.Install(t.Context(), installation)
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

	if reused, err := service.Install(t.Context(), selected); err != nil || reused != path {
		t.Fatalf("second command reuse: %s %v", reused, err)
	}

	if _, err := LoadLaunch(t.Context(), path); err == nil {
		t.Fatal("legacy baseline launch accepted missing executable")
	}

	if fixture.calls != calls || !reflect.DeepEqual(before, treeMetadata(t, service.storageDirectory)) {
		t.Fatal("independent selected launch performed preparation")
	}
}

func TestCommandPreparationUsesSelectedLegacyEnvironment(t *testing.T) {
	service, fixture := newTestService(t)
	first := testInstallation(t, service)
	first.FormatVersion = 1
	firstPath, err := service.Install(t.Context(), first)
	if err != nil {
		t.Fatal(err)
	}

	hidden := filepath.Dir(firstPath) + ".hidden"
	if err := os.Rename(filepath.Dir(firstPath), hidden); err != nil {
		t.Fatal(err)
	}

	second := first
	second.Recipe = first.Recipe.clone()
	second.Recipe.Launch.Arguments = []string{"distinct old installation"}
	secondPath, err := service.Install(t.Context(), second)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Rename(hidden, filepath.Dir(firstPath)); err != nil {
		t.Fatal(err)
	}

	paths := []string{firstPath, secondPath}
	slices.Sort(paths)
	selectedPath := paths[1]
	command := filepath.Join(filepath.Dir(selectedPath), fixturePackage, "bin/selected")
	writeTestFile(t, command, "#!/bin/sh\nexit 0\n", 0700)
	fixture.CommandPath = command
	if err := service.PrepareCommand(t.Context(), selectedPath, "selected"); err != nil {
		t.Fatal(err)
	}

	if launch, err := LoadCommand(t.Context(), selectedPath, "selected", nil); err != nil || launch.Command != command {
		t.Fatalf("selected environment lookup = %+v %v", launch, err)
	}

	if _, err := LoadCommand(t.Context(), paths[0], "selected", nil); !errors.Is(err, ErrCommandLookupMissing) {
		t.Fatalf("lookup prepared in unrelated environment: %v", err)
	}
}

func TestCanceledInspectionDoesNotRecommendReplacingInstallation(t *testing.T) {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		err := installationInspectionError("/private/installations/example/launch.json", cause)
		if !errors.Is(err, cause) || strings.Contains(err.Error(), "move") {
			t.Fatalf("canceled inspection suggested replacement: %v", err)
		}

		effects := installationRecoveryError("/private/installations/example/launch.json", cause)
		if !errors.Is(effects, cause) || !strings.Contains(effects.Error(), "move only") {
			t.Fatalf("uncertain package effects omitted recovery: %v", effects)
		}
	}
}
