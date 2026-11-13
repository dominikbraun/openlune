package application_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/verification"
)

const managedManifest = `version: "0.1"
mcp:
  managed:
    transport: stdio
    command: server
    args: [--stdio]
    env:
      LITERAL: '${UNCHANGED}; $(literal)'
    install:
      tools:
        - tool: fixture
          version: candidate-channel
`

// This offline executable exercises the concrete mise integration. It implements
// only the fixture's public command responses and installs a tiny stdio program.
const workflowMise = `#!/bin/sh
set -eu
root="${PWD%/managed}"
toolroot="$root/data/installs/fixture/1"
case "$1" in
lock)
  printf 'opaque native lock\n' > mise.lock
  ;;
install)
  mkdir -p "$toolroot/bin"
  cat > "$toolroot/bin/server" <<'SERVER'
#!/bin/sh
printf '%s\n' "$LITERAL" "$PWD"
exec /bin/cat
SERVER
  chmod 700 "$toolroot/bin/server"
  ;;
ls)
  printf '{"fixture":[{"version":"resolved-channel","install_path":"%s","installed":true,"active":true}]}' "$toolroot"
  ;;
where) printf '%s' "$toolroot" ;;
which) printf '%s/bin/server' "$toolroot" ;;
env) printf '{"PATH":"%s/bin:/usr/bin:/bin:/usr/sbin:/sbin"}' "$toolroot" ;;
*) exit 45 ;;
esac
`

func mcpFixture(t *testing.T, manifestContent string) (string, planning.Service) {
	t.Helper()
	root := t.TempDir()
	write(t, root, "openlune/manifest.yaml", []byte(manifestContent))
	service := planner(t)
	var err error
	service.Executable, err = os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	return root, service
}

func workflowProvisioner(t *testing.T, root, script string) (application.Provisioner, *int) {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("managed provisioning is qualified only on darwin/arm64")
	}

	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	directory := t.TempDir()
	write(t, directory, "mise", []byte(script))
	if err := os.Chmod(filepath.Join(directory, "mise"), 0700); err != nil {
		t.Fatal(err)
	}

	calls := 0
	integration, err := mise.NewClient(func(context.Context) (string, error) {
		calls++
		return filepath.Join(directory, "mise"), nil
	})
	if err != nil {
		t.Fatal(err)
	}

	service, err := provision.NewService(mcp.Storage(root), integration)
	if err != nil {
		t.Fatal(err)
	}

	return service, &calls
}

func TestManagedMCPResolveReviewInstallLaunchAndRepeat(t *testing.T) {
	root, planner := mcpFixture(t, managedManifest)
	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	service := application.Service{
		Planner: planner,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			return provisioner, nil
		},
	}
	request := request(root, client.CopilotCLI)
	var progress []application.ProvisioningProgress
	request.Progress = func(event application.ProvisioningProgress) {
		progress = append(progress, event)
	}
	reviews := 0
	request.Confirm = func(_ context.Context, plan planning.Result) (bool, error) {
		reviews++
		if reviews == 1 && (*calls != 0 || plan.MCP.Servers[0].Status != mcp.Unresolved) {
			t.Fatal("unresolved review ran preparation or omitted it")
		}

		if reviews == 2 && (*calls != 1 || plan.MCP.Servers[0].Status != mcp.Install || len(plan.MCP.Servers[0].Lock.NativeFiles) == 0) {
			t.Fatal("resolved review did not show concrete locks before install")
		}

		return true, nil
	}

	initial, err := service.Apply(ctx, request)
	if err != nil || initial.Changed != 2 || initial.Resolved != 1 || initial.Installed != 1 || reviews != 2 || *calls != 2 {
		t.Fatalf("fresh MCP apply: %#v; reviews=%d calls=%d: %v", initial, reviews, *calls, err)
	}

	wantProgress := []application.ProvisioningProgress{
		{
			Operation: application.ResolveOperation,
			ServerID:  "managed",
			Total:     1,
		},
		{
			Operation: application.ResolveOperation,
			ServerID:  "managed",
			Completed: 1,
			Total:     1,
			Done:      true,
		},
		{
			Operation: application.InstallOperation,
			ServerID:  "managed",
			Total:     1,
		},
		{
			Operation: application.InstallOperation,
			ServerID:  "managed",
			Completed: 1,
			Total:     1,
			Done:      true,
		},
	}

	if !reflect.DeepEqual(progress, wantProgress) {
		t.Fatalf("progress = %#v, want %#v", progress, wantProgress)
	}

	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	// Launch uses saved state even when the manifest is unreadable and PATH is
	// unrelated. Protocol bytes must not contain configuration status messages.
	manifest := read(t, root, "openlune/manifest.yaml")
	write(t, root, "openlune/manifest.yaml", []byte("not YAML: ["))
	t.Setenv("PATH", "")
	var output, errorOutput bytes.Buffer
	if err := mcp.Run(ctx, root, "managed", strings.NewReader("protocol bytes\n"), &output, &errorOutput); err != nil {
		t.Fatal(err)
	}

	if output.String() != "${UNCHANGED}; $(literal)\n"+root+"\nprotocol bytes\n" || errorOutput.Len() != 0 || *calls != 2 {
		t.Fatalf("saved launch changed literal settings or ran mise: %q / %s", &output, &errorOutput)
	}

	write(t, root, "openlune/manifest.yaml", manifest)
	before := fileMetadata(t, root)
	request.Confirm = approved
	progress = nil
	repeat, err := service.Apply(ctx, request)
	if err != nil || repeat != (application.Result{}) || *calls != 2 {
		t.Fatalf("repeat apply: %#v; calls=%d: %v", repeat, *calls, err)
	}

	if len(progress) != 0 {
		t.Fatal("unchanged reuse reported provisioning", progress)
	}

	assertMetadata(t, before, fileMetadata(t, root))
	verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
		RepositoryRoot: root,
		Client:         client.CopilotCLI,
	})
	if err != nil || len(verified.Findings) != 0 {
		t.Fatalf("managed verify: %#v %v", verified, err)
	}

	lock, err := mcp.DecodeLock(read(t, root, "openlune/openlune.lock"))
	if err != nil {
		t.Fatal(err)
	}

	recordPath, err := provision.RecordPath(mcp.Storage(root), lock.Servers["managed"])
	if err != nil {
		t.Fatal(err)
	}

	command := filepath.Join(filepath.Dir(recordPath), "data/installs/fixture/1/bin/server")
	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}

	output.Reset()
	if err := mcp.Run(ctx, root, "managed", nil, &output, &errorOutput); err == nil || output.Len() != 0 || *calls != 2 {
		t.Fatalf("missing executable launched or acquired mise: %v", err)
	}

	if _, err := service.Apply(ctx, request); err == nil || *calls != 2 {
		t.Fatalf("apply repaired a missing executable implicitly: %v", err)
	}
}

// Capture content, mode and modification time so repeat apply proves no writes.
func fileMetadata(t *testing.T, root string) map[string]string {
	t.Helper()
	metadata := make(map[string]string)
	err := filepath.WalkDir(root, func(name string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}

		metadata[name] = fmt.Sprintf("%v/%d/%d", info.Mode(), info.Size(), info.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return metadata
}

func assertMetadata(t *testing.T, before, after map[string]string) {
	t.Helper()
	left, _ := json.Marshal(before)
	right, _ := json.Marshal(after)
	if !bytes.Equal(left, right) {
		t.Fatal("unchanged apply wrote files or directories")
	}
}

func TestMCPFailuresPublishNoConfiguration(t *testing.T) {
	for _, scenario := range []string{"initial-refusal", "resolved-refusal", "resolve-error", "install-error", "collision", "edit-during-resolved-review", "edit-during-install"} {
		t.Run(scenario, func(t *testing.T) {
			root, planner := mcpFixture(t, managedManifest)
			script := workflowMise
			if scenario == "resolve-error" {
				script = strings.Replace(script, "lock)\n", "lock)\nexit 33\n", 1)
			}

			if scenario == "install-error" {
				script = strings.Replace(script, "install)\n", "install)\nexit 34\n", 1)
			}

			provisioner, calls := workflowProvisioner(t, root, script)
			if scenario == "edit-during-install" {
				provisioner = mutatingProvisioner{
					Provisioner: provisioner,
					mutate: func() {
						write(t, root, ".mcp.json", []byte(`{"mcpServers":{"user":{"command":"keep"}}}`))
					},
				}
			}

			service := application.Service{
				Planner: planner,
				ProvisionerFor: func(string) (application.Provisioner, error) {
					return provisioner, nil
				},
			}
			if scenario == "collision" {
				write(t, root, ".mcp.json", []byte(`{"mcpServers":{"managed":{"command":"keep"}}}`))
			}

			reviews := 0
			req := request(root, client.CopilotCLI)
			var progress []application.ProvisioningProgress
			req.Progress = func(event application.ProvisioningProgress) {
				progress = append(progress, event)
			}
			req.Confirm = func(_ context.Context, _ planning.Result) (bool, error) {
				reviews++
				if scenario == "edit-during-resolved-review" && reviews == 2 {
					write(t, root, "openlune/manifest.yaml", []byte(strings.ReplaceAll(managedManifest, "--stdio", "--changed")))
				}

				return !(scenario == "initial-refusal" && reviews == 1 || scenario == "resolved-refusal" && reviews == 2), nil
			}
			if _, err := service.Apply(ctx, req); err == nil {
				t.Fatal("expected failure")
			}

			if scenario == "resolve-error" || scenario == "install-error" {
				last := progress[len(progress)-1]
				if !last.Done || last.Err == nil || last.Completed != 0 {
					t.Fatal("failed operation reported completion", progress)
				}
			}

			for _, name := range []string{mcp.LaunchPath, planning.OwnershipPath, "openlune/openlune.lock"} {
				if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
					t.Fatalf("published %s on failure: %v", name, err)
				}
			}

			if scenario == "initial-refusal" || scenario == "collision" {
				if *calls != 0 || len(progress) != 0 {
					t.Fatal("conflict or refusal acquired mise")
				}
			}
		})
	}
}

type mutatingProvisioner struct {
	application.Provisioner
	mutate func()
}

func (service mutatingProvisioner) Install(ctx context.Context, lock provision.Lock) (string, error) {
	result, err := service.Provisioner.Install(ctx, lock)
	service.mutate()

	return result, err
}

func TestExternalMCPPreservesUnrelatedJSONAndRejectsEdits(t *testing.T) {
	for _, id := range []client.ID{client.ClaudeCode, client.CopilotCLI} {
		t.Run(string(id), func(t *testing.T) {
			root, planner := mcpFixture(t, "version: \"0.1\"\nmcp:\n  echo:\n    transport: stdio\n    command: /bin/cat\n")
			write(t, root, ".mcp.json", []byte(`{"mcpServers":{"unrelated":{"command":"keep","unknown":[1,9007199254740993]}},"custom":{"setting":false}}`))
			service := application.Service{Planner: planner}
			if _, err := service.Apply(ctx, request(root, id)); err != nil {
				t.Fatal(err)
			}

			content := read(t, root, ".mcp.json")
			if !bytes.Contains(content, []byte("9007199254740993")) || !bytes.Contains(content, []byte(`"setting": false`)) || !bytes.Contains(content, []byte(`"unrelated"`)) {
				t.Fatalf("lost unrelated settings: %s", content)
			}

			// Whitespace and key ordering in owned entries are not local edits.
			var document map[string]any
			if err := json.Unmarshal(content, &document); err != nil {
				t.Fatal(err)
			}

			document["extra"] = true
			content, _ = json.Marshal(document)
			write(t, root, ".mcp.json", content)
			before := fileMetadata(t, root)
			if result, err := service.Apply(ctx, request(root, id)); err != nil || result.Changed != 0 {
				t.Fatalf("unrelated edit blocked repeat: %#v %v", result, err)
			}

			assertMetadata(t, before, fileMetadata(t, root))
			servers := document["mcpServers"].(map[string]any)
			servers["echo"].(map[string]any)["command"] = "changed"
			content, _ = json.Marshal(document)
			write(t, root, ".mcp.json", content)
			if _, err := service.Apply(ctx, request(root, id)); err == nil || !strings.Contains(err.Error(), "locally modified") {
				t.Fatalf("owned edit was not rejected: %v", err)
			}
		})
	}
}

func TestMultipleMCPServersShareIdenticalLocksAndRetainRemovedResources(t *testing.T) {
	second := strings.Replace(strings.SplitN(managedManifest, "mcp:\n", 2)[1], "  managed:", "  other:", 1)
	root, planner := mcpFixture(t, managedManifest+second)
	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	service := application.Service{
		Planner: planner,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			return provisioner, nil
		},
	}
	req := request(root, client.CopilotCLI)
	var progress []application.ProvisioningProgress
	req.Progress = func(event application.ProvisioningProgress) {
		progress = append(progress, event)
	}
	result, err := service.Apply(ctx, req)
	if err != nil || result.Resolved != 2 || result.Installed != 1 || *calls != 3 {
		t.Fatalf("multiple server workflow: %#v calls=%d %v", result, *calls, err)
	}

	if len(progress) != 6 || progress[0].Total != 2 || progress[3].Completed != 2 || progress[4].Total != 1 || progress[5].Completed != 1 {
		t.Fatal("progress did not count recipes and distinct environments separately", progress)
	}

	lockBytes := read(t, root, "openlune/openlune.lock")
	lock, err := mcp.DecodeLock(lockBytes)
	if err != nil || len(lock.Servers) != 2 {
		t.Fatalf("combined lock: %#v %v", lock, err)
	}

	shared := plan(t, planner, root, client.CopilotCLI)
	if shared.MCP.Servers[0].RecordPath != shared.MCP.Servers[1].RecordPath {
		t.Fatal("identical server recipes did not share their installation")
	}

	// A later plan must inspect the environment again, even when both servers
	// reused it in the previous plan.
	command := filepath.Join(filepath.Dir(shared.MCP.Servers[0].RecordPath), "data/installs/fixture/1/bin/server")
	commandContent, err := os.ReadFile(command)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}

	if _, err := planner.Plan(ctx, planning.Request{
		RepositoryRoot: root,
		Client:         client.CopilotCLI,
	}); err == nil {
		t.Fatal("a new plan reused stale installation readiness")
	}

	if err := os.WriteFile(command, commandContent, 0700); err != nil {
		t.Fatal(err)
	}

	write(t, root, "openlune/manifest.yaml", []byte(managedManifest))
	before := fileMetadata(t, root)
	removed, err := service.Apply(ctx, request(root, client.CopilotCLI))
	if err != nil || removed != (application.Result{}) || *calls != 3 {
		t.Fatalf("removal caused writes or installs: %#v %v", removed, err)
	}

	assertMetadata(t, before, fileMetadata(t, root))
	after := plan(t, planner, root, client.CopilotCLI)
	if len(after.Retained) != 1 || after.Retained[0] != ".mcp.json#/mcpServers/other" || !bytes.Equal(lockBytes, read(t, root, "openlune/openlune.lock")) {
		t.Fatalf("removed native entry or lock was discarded: %#v", after.Retained)
	}
}

func TestMCPUsesContainedManifestAliasAndResolvesChangedRecipe(t *testing.T) {
	root, planner := mcpFixture(t, managedManifest)
	if err := os.Rename(filepath.Join(root, "openlune"), filepath.Join(root, "config")); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink("config", filepath.Join(root, "openlune")); err != nil {
		t.Fatal(err)
	}

	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	service := application.Service{
		Planner: planner,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			return provisioner, nil
		},
	}
	if _, err := service.Apply(ctx, request(root, client.CopilotCLI)); err != nil {
		t.Fatal(err)
	}

	before := read(t, root, "config/openlune.lock")
	changed := strings.ReplaceAll(managedManifest, "candidate-channel", "another-channel")
	write(t, root, "config/manifest.yaml", []byte(changed))
	preview := plan(t, planner, root, client.CopilotCLI)
	if preview.MCP.LockPath != "config/openlune.lock" || preview.MCP.Servers[0].Status != mcp.Unresolved || *calls != 2 {
		t.Fatalf("changed recipe was not unresolved offline: %#v; calls=%d", preview.MCP, *calls)
	}

	result, err := service.Apply(ctx, request(root, client.CopilotCLI))
	if err != nil || result.Resolved != 1 || result.Installed != 1 || result.Changed != 1 || *calls != 4 || bytes.Equal(before, read(t, root, "config/openlune.lock")) {
		t.Fatalf("changed recipe did not get an independent lock and binding: %#v %v", result, err)
	}
}

func TestUnsafeMCPStorageFailsBeforeAcquisition(t *testing.T) {
	root, planner := mcpFixture(t, managedManifest)
	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	if err := os.Mkdir(filepath.Join(root, ".openlune"), 0700); err != nil {
		t.Fatal(err)
	}

	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, ".openlune/provision")); err != nil {
		t.Fatal(err)
	}

	service := application.Service{
		Planner: planner,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			return provisioner, nil
		},
	}
	if _, err := service.Apply(ctx, request(root, client.CopilotCLI)); err == nil || !strings.Contains(err.Error(), "symlink") || *calls != 0 {
		t.Fatalf("unsafe storage acquired mise: %v calls=%d", err, *calls)
	}

	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("unsafe storage was modified: %v %v", entries, err)
	}
}
