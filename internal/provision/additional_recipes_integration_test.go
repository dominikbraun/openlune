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

	"github.com/dominikbraun/openlune/internal/initialization"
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
				Tool:           "uv",
				VersionRequest: "0.12.10",
			},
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
	installation, err := NewInstallation(recipe)
	if err != nil {
		t.Fatal(err)
	}

	recordPath, err := service.Install(ctx, installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}

	var record launchRecord

	if err := json.Unmarshal(content, &record); err != nil {
		t.Fatal(err)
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

	if err := runSavedLaunch(ctx, recordPath, repository, nil, &output, &errorOutput); err != nil || strings.TrimSpace(output.String()) != "3.2.4" {
		t.Fatalf("saved direct launch: output=%s stderr=%s error=%v", &output, &errorOutput, err)
	}

	before := treeMetadata(t, storage)
	beforeAcquisitions := *acquisitions
	reused, err := service.Install(ctx, installation, nil)
	if err != nil || reused != recordPath || *acquisitions != beforeAcquisitions || !reflect.DeepEqual(treeMetadata(t, storage), before) {
		t.Fatalf("unchanged reuse performed work or failed: path=%s error=%v", reused, err)
	}

	paths, err := mise.InstallationPaths(record.Installations, record.Requirements, record.Installation.Recipe.Tools)
	if err != nil {
		t.Fatal(err)
	}

	launch, err := loadSavedLaunch(ctx, recordPath)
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
		launchErr := runSavedLaunch(ctx, recordPath, repository, nil, &output, &errorOutput)
		_, reuseErr := service.Install(ctx, installation, nil)
		unchanged := reflect.DeepEqual(treeMetadata(t, storage), before)
		restoreErr := os.Rename(hidden, path)
		if launchErr == nil || reuseErr == nil || restoreErr != nil || !unchanged || *acquisitions != beforeAcquisitions || output.Len() != 0 {
			t.Fatalf("missing %s: launch=%v reuse=%v restore=%v unchanged=%v", path, launchErr, reuseErr, restoreErr, unchanged)
		}
	}

	t.Log("Python HTTPie 3.2.4 through uv; saved direct launch, zero-write reuse and missing executable/all installation-root failures with mise unavailable")
}

// A real npm wrapper must work as an initializer independently of the server command.
func TestTypeScriptInitializationIntegration(t *testing.T) {
	service, _, _ := newIntegrationService(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()

	installation, err := NewInstallation(Recipe{
		Tools: []mise.ToolRequirement{
			{
				Tool:           "node",
				VersionRequest: "24.22.3",
			},
			{
				Tool:           "npm:typescript",
				VersionRequest: "5.9.3",
			},
		},
		Launch: LaunchSpec{
			Command:   "node",
			Arguments: []string{"--version"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	recordPath, err := service.Install(ctx, installation, nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := service.PrepareCommand(ctx, recordPath, "tsc"); err != nil {
		t.Fatal(err)
	}

	command, err := LoadCommand(ctx, recordPath, "tsc", nil)
	if err != nil {
		t.Fatal(err)
	}

	repository, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	identity, err := installation.Identity()
	if err != nil {
		t.Fatal(err)
	}

	inputs := initialization.Inputs{
		ServerID:       "typescript",
		RepositoryRoot: repository,
		Declaration: initialization.Declaration{
			Command:   "tsc",
			Arguments: []string{"--init"},
		},
		Executable:     command.Command,
		Environment:    initialization.EnvironmentMap(command.Environment),
		InstallationID: identity,
	}
	var output bytes.Buffer
	if _, err := initialization.Execute(ctx, inputs, initialization.NoDecision, &output, &output); err != nil {
		t.Fatalf("run managed tsc initializer: %v: %s", err, &output)
	}

	config, err := os.ReadFile(filepath.Join(repository, "tsconfig.json"))
	if err != nil || !bytes.Contains(config, []byte(`"compilerOptions"`)) {
		t.Fatalf("initializer did not create TypeScript configuration: %v: %s", err, &output)
	}
}
