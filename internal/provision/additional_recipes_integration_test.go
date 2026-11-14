package provision

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dominikbraun/openlune/internal/mise"
)

// TestPythonPackageIntegration qualifies a Python application with dependencies.
// It uses the same opt-in acquisition and fresh private stores as the other real
// provisioning checks. The recipe declares the installer and interpreter itself.
func TestPythonPackageIntegration(t *testing.T) {
	service, acquisitions, storage := newIntegrationService(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()

	recipe := Recipe{
		Tools: []mise.ToolRequirement{
			{
				Tool:           "python",
				VersionRequest: "3.13.9",
			},
			{
				Tool:           "pipx",
				VersionRequest: "1.8.0",
			},
			{
				Tool:           "pypi:httpie[uvx=false]",
				VersionRequest: "3.2.4",
			},
		},
		Launch: LaunchSpec{
			Command:   "http",
			Arguments: []string{"--version"},
		},
	}
	lock, err := service.Resolve(ctx, recipe)
	if err != nil {
		t.Fatal(err)
	}

	content, err := lock.Encode()
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := DecodeLock(content)
	if err != nil || !reflect.DeepEqual(decoded, lock) {
		t.Fatalf("portable lock round trip changed native files: %v", err)
	}

	for _, file := range lock.NativeFiles {
		t.Logf("native lock %s: %d bytes, sha256 %s", file.Path, len(file.Content), file.SHA256)
	}

	recordPath, err := service.Install(ctx, decoded)
	if err != nil {
		t.Fatal(err)
	}

	content, err = os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}

	var record launchRecord

	if err := json.Unmarshal(content, &record); err != nil {
		t.Fatal(err)
	}

	for _, file := range lock.NativeFiles {
		installed, err := os.ReadFile(filepath.Join(record.Directory, "managed", file.Path))
		if err != nil || !bytes.Equal(installed, file.Content) {
			t.Fatalf("installed native lock %s changed: %v", file.Path, err)
		}
	}

	for _, installation := range record.Installations {
		t.Logf("installation: %+v", installation)
	}

	// Removing mise proves that saved launch, reuse and missing-state checks do
	// not need a package manager. The acquisition counter also detects any attempt.
	if err := os.Rename(filepath.Join(storage, "mise"), filepath.Join(storage, "mise.unavailable")); err != nil {
		t.Fatal(err)
	}

	repository := t.TempDir()
	var output, errorOutput bytes.Buffer

	if err := Run(ctx, recordPath, repository, nil, &output, &errorOutput); err != nil || strings.TrimSpace(output.String()) != "3.2.4" {
		t.Fatalf("saved direct launch: output=%s stderr=%s error=%v", &output, &errorOutput, err)
	}

	before := treeMetadata(t, storage)
	beforeAcquisitions := *acquisitions
	reused, err := service.Install(ctx, lock)
	if err != nil || reused != recordPath || *acquisitions != beforeAcquisitions || !reflect.DeepEqual(treeMetadata(t, storage), before) {
		t.Fatalf("unchanged reuse performed work or failed: path=%s error=%v", reused, err)
	}

	paths, err := mise.InstallationPaths(record.Installations, record.Requirements, record.Lock.Recipe.Tools)
	if err != nil {
		t.Fatal(err)
	}

	launch, err := LoadLaunch(ctx, recordPath)
	if err != nil {
		t.Fatal(err)
	}

	missingPaths := []string{launch.Command}
	for _, path := range paths {
		missingPaths = append(missingPaths, filepath.Join(record.Directory, path))
	}

	for _, path := range missingPaths {
		hidden := path + ".hidden"
		if err := os.Rename(path, hidden); err != nil {
			t.Fatal(err)
		}

		before := treeMetadata(t, storage)
		output.Reset()
		errorOutput.Reset()
		launchErr := Run(ctx, recordPath, repository, nil, &output, &errorOutput)
		_, reuseErr := service.Install(ctx, lock)
		unchanged := reflect.DeepEqual(treeMetadata(t, storage), before)
		restoreErr := os.Rename(hidden, path)
		if launchErr == nil || reuseErr == nil || restoreErr != nil || !unchanged || *acquisitions != beforeAcquisitions || output.Len() != 0 {
			t.Fatalf("missing %s: launch=%v reuse=%v restore=%v unchanged=%v", path, launchErr, reuseErr, restoreErr, unchanged)
		}
	}

	t.Logf("Python HTTPie 3.2.4; %d native lock files; saved direct launch, zero-write reuse and missing executable/all installation-root failures with mise unavailable", len(lock.NativeFiles))
}

// TestPythonGraphPrerequisiteIntegration records the pinned mise behavior when
// resolution starts without uv installed. It documents a preparation gap rather
// than asserting that Python packages cannot support graph-locked installation.
func TestPythonGraphPrerequisiteIntegration(t *testing.T) {
	for _, installer := range []mise.ToolRequirement{
		{
			Tool:           "uv",
			VersionRequest: "0.12.10",
		},
		{
			Tool:           "pipx",
			VersionRequest: "1.8.0",
		},
	} {
		t.Run(installer.Tool, func(t *testing.T) {
			service, _, storage := newIntegrationService(t)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
			defer cancel()

			recipe := Recipe{
				Tools: []mise.ToolRequirement{
					{
						Tool:           "python",
						VersionRequest: "3.13.9",
					},
					installer,
					{
						Tool:           "pypi:httpie",
						VersionRequest: "3.2.4",
					},
				},
				Launch: LaunchSpec{
					Command:   "http",
					Arguments: []string{"--version"},
				},
			}
			lock, err := service.Resolve(ctx, recipe)
			if err != nil {
				t.Fatal(err)
			}

			if len(lock.NativeFiles) != 1 || lock.NativeFiles[0].Path != "mise.lock" {
				t.Fatal("mise now produced dependency sidecars; revisit the recorded preparation gap")
			}

			recordPath, err := RecordPath(storage, lock)
			if err != nil {
				t.Fatal(err)
			}

			_, err = service.Install(ctx, lock)
			if err == nil || !strings.Contains(err.Error(), "has no uv dependency graph; run `mise lock`") {
				t.Fatalf("expected the recorded missing graph failure: %v", err)
			}

			if _, err := os.Stat(recordPath); !os.IsNotExist(err) {
				t.Fatalf("failed graph install published a launch record: %v", err)
			}

			t.Logf("%s %s: main lock only; locked HTTPie install rejected missing uv graph; no launch record", installer.Tool, installer.VersionRequest)
		})
	}
}
