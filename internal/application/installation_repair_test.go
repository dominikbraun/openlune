package application_test

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
)

func TestLegacyInstallationRequiresRepairAndExplicitInitializerRerun(t *testing.T) {
	manifest := strings.Replace(managedManifest, "    args: [--stdio]", "    args: [--stdio]\n    initialize:\n      command: indexer\n      args: [init]", 1)
	script := strings.Replace(workflowMise, "chmod 700", `cat > "$toolroot/bin/indexer" <<'INDEXER'
#!/bin/sh
printf 'run\n' >> initialized
INDEXER
  chmod 700 "$toolroot/bin/indexer"
  chmod 700`, 1)
	script = strings.Replace(script, "which) printf '%s/bin/server' \"$toolroot\"", "which) printf '%s/bin/%s' \"$toolroot\" \"$2\"", 1)
	root, planner := mcpFixture(t, manifest)
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	provisioner, calls := workflowProvisioner(t, root, script)
	service := application.Service{
		Planner:        planner,
		ProvisionerFor: func(string) (application.Provisioner, error) { return provisioner, nil },
	}

	req := request(root, client.CopilotCLI)

	if _, err := service.Apply(t.Context(), req); err != nil {
		t.Fatal(err)
	}

	original := plan(t, planner, root, client.CopilotCLI).MCP.Servers[0].RecordPath
	legacyDirectory := filepath.Join(filepath.Dir(filepath.Dir(original)), strings.Repeat("a", 64))
	if err := os.Rename(filepath.Dir(original), legacyDirectory); err != nil {
		t.Fatal(err)
	}

	legacyPath := filepath.Join(legacyDirectory, "launch.json")
	// A version-4 record belonged to a different, lock-derived directory. Its old
	// command lookups remain inside that directory and are never adopted.

	write(t, root, strings.TrimPrefix(legacyPath, root+string(filepath.Separator)), []byte(`{"version":4,"lock":{"nativeFiles":[]}}`))
	var launches map[string]any

	if err := json.Unmarshal(read(t, root, mcp.LaunchPath), &launches); err != nil {
		t.Fatal(err)
	}
	launches["servers"].(map[string]any)["managed"].(map[string]any)["recordPath"] = legacyPath
	launchContent, err := json.MarshalIndent(launches, "", "  ")
	if err != nil {
		t.Fatal(err)
	}

	write(t, root, mcp.LaunchPath, launchContent)
	var ownership planning.Ownership

	if err := json.Unmarshal(read(t, root, planning.OwnershipPath), &ownership); err != nil {
		t.Fatal(err)
	}

	for index := range ownership.Records {
		if ownership.Records[index].Path == mcp.LaunchPath {
			ownership.Records[index].SHA256 = sha256.Sum256(launchContent)
		}
	}

	ownershipContent, err := json.MarshalIndent(ownership, "", "  ")
	if err != nil {
		t.Fatal(err)
	}

	write(t, root, planning.OwnershipPath, ownershipContent)
	attemptPath, err := initialization.AttemptPath("managed")
	if err != nil {
		t.Fatal(err)
	}

	attempt, err := initialization.DecodeAttempt(read(t, root, attemptPath))
	if err != nil {
		t.Fatal(err)
	}

	attempt.InputDigest = strings.Repeat("b", 64)
	attemptContent, err := attempt.Encode()
	if err != nil {
		t.Fatal(err)
	}

	write(t, root, attemptPath, attemptContent)

	before := fileMetadata(t, root)
	beforeCalls := *calls

	if _, err := service.Apply(t.Context(), req); err == nil || !strings.Contains(err.Error(), "legacy") || !strings.Contains(err.Error(), "retain ownership and initialization attempts") {
		t.Fatalf("legacy installation did not require explicit repair: %v", err)
	}

	if *calls != beforeCalls {
		t.Fatal("legacy state acquired mise")
	}

	assertMetadata(t, before, fileMetadata(t, root))

	// Explicit repair preserves configuration ownership and the previous attempt.
	if err := os.Rename(legacyDirectory, legacyDirectory+".inspected"); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Apply(t.Context(), req); err == nil || !strings.Contains(err.Error(), "rerun") {
		t.Fatalf("old success became fresh initialization: %v", err)
	}

	if string(read(t, root, "initialized")) != "run\n" {
		t.Fatal("repair repeated initializer effects implicitly")
	}

	if string(read(t, root, attemptPath)) != string(attemptContent) {
		t.Fatal("repair rewrote old attempt without authorization")
	}

	req.InitializationDecisions = map[string]initialization.Decision{"managed": initialization.Rerun}
	result, err := service.Apply(t.Context(), req)
	if err != nil || result.Initialized != 1 {
		t.Fatalf("explicit rerun after repair: %#v %v", result, err)
	}

	if string(read(t, root, "initialized")) != "run\nrun\n" {
		t.Fatal("explicit rerun did not execute once")
	}
}

func TestObsoleteSharedLockPathsAreIgnoredAndPreserved(t *testing.T) {
	for _, kind := range []string{"malformed", "directory", "dangling symlink", "unreadable"} {
		t.Run(kind, func(t *testing.T) {
			root, planner := mcpFixture(t, managedManifest)
			path := filepath.Join(root, "openlune/openlune.lock")

			switch kind {
			case "malformed":
				write(t, root, "openlune/openlune.lock", []byte("malformed legacy lock"))
			case "directory":
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			case "dangling symlink":
				if err := os.Symlink("nonexistent", path); err != nil {
					t.Fatal(err)
				}
			case "unreadable":
				write(t, root, "openlune/openlune.lock", []byte("legacy lock"))
				if err := os.Chmod(path, 0000); err != nil {
					t.Fatal(err)
				}
			}

			provisioner, _ := workflowProvisioner(t, root, workflowMise)
			service := application.Service{
				Planner:        planner,
				ProvisionerFor: func(string) (application.Provisioner, error) { return provisioner, nil },
			}

			before, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}

			if _, err := service.Apply(t.Context(), request(root, client.CopilotCLI)); err != nil {
				t.Fatal(err)
			}

			after, err := os.Lstat(path)
			if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() || before.ModTime() != after.ModTime() {
				t.Fatalf("obsolete lock path changed: %v", err)
			}
		})
	}
}
