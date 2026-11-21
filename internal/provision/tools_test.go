package provision

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/dominikbraun/openlune/internal/mise"
)

func TestAllMiseReportedInstallationRootsAreChecked(t *testing.T) {
	t.Parallel()

	service, client := newTestService(t)
	helper := mise.ToolRequirement{
		Tool:           "installer-helper",
		VersionRequest: "upstream-selected",
	}
	client.ExtraTools = []mise.ToolRequirement{helper}
	installation := testInstallation(t, service)
	recordPath, err := service.Install(context.Background(), installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	var record launchRecord
	content, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}

	if err := json.Unmarshal(content, &record); err != nil {
		t.Fatal(err)
	}

	if len(record.Installations) != len(installation.Recipe.Tools)+1 {
		t.Fatal("mise's additional installation was omitted")
	}

	operations := client.calls
	if err := os.RemoveAll(filepath.Join(record.Directory, fixtureInstallPath(helper))); err != nil {
		t.Fatal(err)
	}

	if _, err := loadSavedLaunch(context.Background(), recordPath); err == nil || client.calls != operations {
		t.Fatalf("missing mise-managed helper was accepted or retriggered mise: %v", err)
	}
}

func TestToolCountAndSelectorsAreDelegated(t *testing.T) {
	t.Parallel()

	service, client := newTestService(t)
	recipe := Recipe{Launch: LaunchSpec{Command: "server"}}

	for index := range 20 {
		recipe.Tools = append(recipe.Tools, mise.ToolRequirement{
			Tool:           fmt.Sprintf("future-backend:tool-%d", index),
			VersionRequest: "revision/tag-with-non-semver-syntax",
		})
	}

	client.Recipe = recipe
	installation, err := NewInstallation(recipe)
	if err != nil {
		t.Fatal(err)
	}

	recordPath, err := service.Install(context.Background(), installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := loadSavedLaunch(context.Background(), recordPath); err != nil {
		t.Fatal(err)
	}
}

func TestExecutableCrossToolSymlinks(t *testing.T) {
	t.Parallel()

	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	first := "data/first-tool"
	second := "data/second-tool"
	writeTestFile(t, filepath.Join(directory, first, "bin/runtime"), "runtime", 0775)
	writeTestFile(t, filepath.Join(directory, second, "bin/server"), "server", 0700)
	link := filepath.Join(directory, second, "bin/runtime")

	if err := os.Chmod(filepath.Join(directory, first, "bin/runtime"), 0775); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(filepath.Join(directory, first, "bin/runtime"), link); err != nil {
		t.Fatal(err)
	}

	roots := []string{filepath.Join(directory, first), filepath.Join(directory, second)}
	if err := installedExecutable(roots, link); err != nil {
		t.Fatalf("cross-tool executable symlink rejected: %v", err)
	}

	mustRemove(t, link)

	if err := os.Symlink("/bin/sh", link); err != nil {
		t.Fatal(err)
	}

	if err := installedExecutable(roots, link); err == nil {
		t.Fatal("external executable symlink accepted")
	}

}

func TestRuntimeEnvironmentIsData(t *testing.T) {
	t.Parallel()

	service, client := newTestService(t)
	recipe := qualifiedRecipe()
	recipe.Launch.Environment["NODE_OPTIONS"] = "--some-user-option"
	recipe.Launch.Environment["JAVA_TOOL_OPTIONS"] = "literal user setting"
	client.Recipe = recipe
	installation, err := NewInstallation(recipe)
	if err != nil {
		t.Fatal(err)
	}

	identity, err := installation.Identity()
	if err != nil {
		t.Fatal(err)
	}

	storage, err := filepath.EvalSymlinks(service.storageDirectory)
	if err != nil {
		t.Fatal(err)
	}

	directory := filepath.Join(storage, "installations", identity)
	client.Environment = map[string]string{
		"PATH":        fixturePath(directory, recipe.Tools),
		"VIRTUAL_ENV": "mise-provided value",
		"NODE_PATH":   "mise-provided value",
	}

	recordPath, err := service.Install(context.Background(), installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	launch, err := loadSavedLaunch(context.Background(), recordPath)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range []string{"NODE_OPTIONS=--some-user-option", "JAVA_TOOL_OPTIONS=literal user setting", "VIRTUAL_ENV=mise-provided value", "NODE_PATH=mise-provided value"} {
		if !slices.Contains(launch.Environment, entry) {
			t.Fatalf("runtime setting was interpreted or discarded: %s", entry)
		}
	}
}
