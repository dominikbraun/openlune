package provision

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestReuseDoesNotAuditInstalledFileContents(t *testing.T) {
	for _, change := range []string{"executable edit", "dependency edit", "missing dependency", "cache file"} {
		t.Run(change, func(t *testing.T) {
			service, client := newTestService(t)
			installation := testInstallation(t, service)
			recordPath, err := service.Install(context.Background(), installation)
			if err != nil {
				t.Fatal(err)
			}

			directory := filepath.Dir(recordPath)
			dependency := filepath.Join(directory, fixturePackage, fixtureBundle, "lib/dist/bin/codegraph.js")
			switch change {
			case "executable edit":
				writeTestFile(t, filepath.Join(directory, fixtureExecutablePath(installation.Recipe)), "edited executable", 0700)
			case "dependency edit":
				writeTestFile(t, dependency, "edited dependency", 0600)
			case "missing dependency":
				mustRemove(t, dependency)
			case "cache file":
				writeTestFile(t, filepath.Join(directory, fixtureNode, "cache/new.cache"), "runtime cache", 0600)
			}

			before := treeMetadata(t, service.storageDirectory)
			operations := client.calls
			if _, err := LoadLaunch(context.Background(), recordPath); err != nil {
				t.Fatalf("installed-file change triggered an audit: %v", err)
			}

			if reused, err := service.Install(context.Background(), installation); err != nil || reused != recordPath {
				t.Fatalf("reuse after installed-file change: %s, %v", reused, err)
			}

			if client.calls != operations || !reflect.DeepEqual(before, treeMetadata(t, service.storageDirectory)) {
				t.Fatal("reuse ran mise or repaired package-managed files")
			}

			content, err := os.ReadFile(recordPath)
			if err != nil {
				t.Fatal(err)
			}

			var record map[string]any
			if err := json.Unmarshal(content, &record); err != nil {
				t.Fatal(err)
			}

			if _, found := record["files"]; found || record["version"] != float64(5) {
				t.Fatal("launch record retained the installed-file inventory")
			}
		})
	}
}
