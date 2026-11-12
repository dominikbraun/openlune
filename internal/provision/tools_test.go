package provision

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/mise"
)

func TestNativeLockFilesAreOpaqueAndOptional(t *testing.T) {
	service, client := newTestService(t)
	client.NoSidecars = true
	lock := resolveTestLock(t, service)

	if len(lock.NativeFiles) != 1 || lock.NativeFiles[0].Path != "mise.lock" {
		t.Fatal("runtime-free tools should not require backend sidecars")
	}

	for _, name := range []string{
		".mise/locks/python-tool/uv.lock",
		".mise/locks/other-tool/new-native-format.bin",
	} {
		content := []byte{0, 0xff, 0x80, '\n'}
		lock.NativeFiles = append(lock.NativeFiles, mise.LockFile{
			Path:    name,
			Content: content,
			SHA256:  digest(content),
		})
	}

	slices.SortFunc(lock.NativeFiles, func(left, right mise.LockFile) int {
		return strings.Compare(left.Path, right.Path)
	})
	encoded, err := lock.Encode()
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := DecodeLock(encoded)
	if err != nil {
		t.Fatal(err)
	}

	for index, file := range lock.NativeFiles {
		if !bytes.Equal(decoded.NativeFiles[index].Content, file.Content) {
			t.Fatalf("native bytes changed for %s", file.Path)
		}
	}
}

func TestAllMiseReportedInstallationsAreVerified(t *testing.T) {
	service, client := newTestService(t)
	helper := mise.ToolRequirement{
		Tool:           "installer-helper",
		VersionRequest: "upstream-selected",
	}
	client.ExtraTools = []mise.ToolRequirement{helper}
	lock := resolveTestLock(t, service)
	recordPath, err := service.Install(context.Background(), lock)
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

	if len(record.Installations) != len(lock.Recipe.Tools)+1 {
		t.Fatal("mise's additional installation was omitted")
	}

	operations := client.calls
	mustRemove(t, filepath.Join(record.Directory, fixtureInstallPath(helper), "bin/tool"))

	if _, err := LoadLaunch(context.Background(), recordPath); err == nil || client.calls != operations {
		t.Fatalf("missing mise-managed helper was accepted or retriggered mise: %v", err)
	}
}

func TestToolCountAndSelectorsAreDelegated(t *testing.T) {
	service, client := newTestService(t)
	recipe := Recipe{Launch: LaunchSpec{Command: "server"}}

	for index := range 20 {
		recipe.Tools = append(recipe.Tools, mise.ToolRequirement{
			Tool:           fmt.Sprintf("future-backend:tool-%d", index),
			VersionRequest: "revision/tag-with-non-semver-syntax",
		})
	}

	client.Recipe = recipe
	lock, err := service.Resolve(context.Background(), recipe)
	if err != nil {
		t.Fatal(err)
	}

	recordPath, err := service.Install(context.Background(), lock)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := LoadLaunch(context.Background(), recordPath); err != nil {
		t.Fatal(err)
	}
}

func TestTrackedCrossToolSymlinks(t *testing.T) {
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

	files, err := inventory(context.Background(), directory, first, second)
	if err != nil || len(files) == 0 {
		t.Fatalf("mise-managed cross-tool symlink/native file mode rejected: %v", err)
	}

	mustRemove(t, link)

	if err := os.Symlink("/bin/sh", link); err != nil {
		t.Fatal(err)
	}

	if err := installedExecutable(roots, link); err == nil {
		t.Fatal("external executable symlink accepted")
	}

	if _, err := inventory(context.Background(), directory, first, second); err == nil {
		t.Fatal("external symlink accepted")
	}
}

func TestRuntimeEnvironmentIsData(t *testing.T) {
	service, client := newTestService(t)
	recipe := qualifiedRecipe()
	recipe.Launch.Environment["NODE_OPTIONS"] = "--some-user-option"
	recipe.Launch.Environment["JAVA_TOOL_OPTIONS"] = "literal user setting"
	client.Recipe = recipe
	lock, err := service.Resolve(context.Background(), recipe)
	if err != nil {
		t.Fatal(err)
	}

	identity, err := lock.identity()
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

	recordPath, err := service.Install(context.Background(), lock)
	if err != nil {
		t.Fatal(err)
	}

	launch, err := LoadLaunch(context.Background(), recordPath)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range []string{"NODE_OPTIONS=--some-user-option", "JAVA_TOOL_OPTIONS=literal user setting", "VIRTUAL_ENV=mise-provided value", "NODE_PATH=mise-provided value"} {
		if !slices.Contains(launch.Environment, entry) {
			t.Fatalf("runtime setting was interpreted or discarded: %s", entry)
		}
	}
}
