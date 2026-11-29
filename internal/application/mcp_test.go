package application_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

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

	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	return storageProvisioner(t, mcp.Storage(root), script)
}

func storageProvisioner(t *testing.T, storage, script string) (application.Provisioner, *int) {
	requirePOSIXFixture(t, "offline mise fixture requires a POSIX shell")

	t.Helper()
	if err := mise.CheckPlatform(); err != nil {
		t.Skip(err)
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

	service, err := provision.NewService(storage, t.TempDir(), integration)
	if err != nil {
		t.Fatal(err)
	}

	return service, &calls
}

// Windows keeps installations in per-user storage. Supplying storage outside
// the checkout exercises the same rules on every host.
func TestInstallationStorageOutsideCheckout(t *testing.T) {
	storage, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	locate := func(string) (string, error) { return storage, nil }
	provisioner, calls := storageProvisioner(t, storage, workflowMise)
	checkout := func() (string, application.Service) {
		root, planner := mcpFixture(t, managedManifest)
		planner.InstallationStorage = locate
		root, err := filepath.EvalSymlinks(root)
		if err != nil {
			t.Fatal(err)
		}

		return root, application.Service{
			Planner: planner,
			ProvisionerFor: func(string) (application.Provisioner, error) {
				return provisioner, nil
			},
		}
	}
	recordPath := func(root string, service application.Service) string {
		t.Helper()

		return plan(t, service.Planner, root, client.Copilot).MCP.Servers[0].RecordPath
	}

	first, firstService := checkout()
	if result, err := firstService.Apply(ctx, request(first, client.Copilot)); err != nil || result.Installed != 1 || *calls != 1 {
		t.Fatalf("apply with outside storage: %#v calls=%d: %v", result, *calls, err)
	}

	firstRecord := recordPath(first, firstService)
	if relative, err := filepath.Rel(filepath.Join(storage, "installations"), firstRecord); err != nil || !filepath.IsLocal(relative) {
		t.Fatalf("launch record %s is outside supplied storage %s", firstRecord, storage)
	}

	if _, err := os.Lstat(mcp.Storage(first)); !os.IsNotExist(err) {
		t.Fatalf("checkout storage was used beside supplied storage: %v", err)
	}

	var output, errorOutput bytes.Buffer

	runner := mcp.Runner{
		Secrets: &launchSecrets{},
		Storage: locate,
	}
	if err := runner.Run(ctx, first, "managed", strings.NewReader("protocol\n"), &output, &errorOutput); err != nil || !strings.HasSuffix(output.String(), first+"\nprotocol\n") {
		t.Fatalf("saved launch from outside storage: %q / %s: %v", &output, &errorOutput, err)
	}

	// The saved launch names supplied storage, so the checkout's own is not accepted for it.
	if err := (mcp.Runner{Secrets: &launchSecrets{}}).Run(ctx, first, "managed", nil, &output, &errorOutput); err == nil {
		t.Fatal("saved launch was accepted for different storage")
	}

	if result, err := firstService.Apply(ctx, request(first, client.Copilot)); err != nil || result != (application.Result{}) || *calls != 1 {
		t.Fatalf("unchanged reuse from outside storage: %#v calls=%d: %v", result, *calls, err)
	}

	// The same installation inputs in another checkout get their own installation.
	second, secondService := checkout()
	if result, err := secondService.Apply(ctx, request(second, client.Copilot)); err != nil || result.Installed != 1 || *calls != 2 {
		t.Fatalf("second checkout did not install separately: %#v calls=%d: %v", result, *calls, err)
	}

	if secondRecord := recordPath(second, secondService); secondRecord == firstRecord {
		t.Fatalf("checkouts share installation %s", firstRecord)
	}

	// Another checkout's record at this checkout's directory must not be reused.
	third, thirdService := checkout()
	record, err := os.ReadFile(firstRecord)
	if err != nil {
		t.Fatal(err)
	}

	thirdRecord := recordPath(third, thirdService)
	if err := os.Mkdir(filepath.Dir(thirdRecord), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(thirdRecord, record, 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := thirdService.Apply(ctx, request(third, client.Copilot)); err == nil || !strings.Contains(err.Error(), "mismatch") || *calls != 2 {
		t.Fatalf("foreign installation was reused: calls=%d: %v", *calls, err)
	}
}

func TestSymlinkedInstallationStorageFailsBeforeAcquisition(t *testing.T) {
	target, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	storage := filepath.Join(filepath.Dir(target), "linked-storage")
	symlinkOrSkip(t, target, storage)
	t.Cleanup(func() { os.Remove(storage) })

	root, planner := mcpFixture(t, managedManifest)
	planner.InstallationStorage = func(string) (string, error) { return storage, nil }
	provisioner, calls := storageProvisioner(t, storage, workflowMise)
	service := application.Service{
		Planner: planner,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			return provisioner, nil
		},
	}

	if _, err := service.Apply(ctx, request(root, client.Copilot)); err == nil || !strings.Contains(err.Error(), "symlink") || *calls != 0 {
		t.Fatalf("symlinked storage was used: calls=%d: %v", *calls, err)
	}

	entries, err := os.ReadDir(target)
	if err != nil || len(entries) != 0 {
		t.Fatalf("symlink target was modified: %v %v", entries, err)
	}
}

func TestManagedMCPReviewInstallLaunchAndRepeat(t *testing.T) {
	root, planner := mcpFixture(t, managedManifest)
	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	service := application.Service{
		Planner: planner,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			return provisioner, nil
		},
	}
	request := request(root, client.Copilot)
	var progress []application.ProvisioningProgress
	request.Progress = func(event application.ProvisioningProgress) {
		progress = append(progress, event)
	}
	reviews := 0
	request.Confirm = func(_ context.Context, plan planning.Result) (bool, error) {
		reviews++
		if reviews == 1 && (*calls != 0 || plan.MCP.Servers[0].Status != mcp.Install) {
			t.Fatal("declaration review ran installation or omitted it")
		}

		return true, nil
	}

	initial, err := service.Apply(ctx, request)
	if err != nil || initial.Changed != 3 || initial.Installed != 1 || reviews != 1 || *calls != 1 {
		t.Fatalf("fresh MCP apply: %#v; reviews=%d calls=%d: %v", initial, reviews, *calls, err)
	}

	wantProgress := []application.ProvisioningProgress{
		{
			ServerID: "managed",
			Total:    1,
		},
		{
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
	if err := (mcp.Runner{Secrets: &launchSecrets{}}).Run(ctx, root, "managed", strings.NewReader("protocol bytes\n"), &output, &errorOutput); err != nil {
		t.Fatal(err)
	}

	if output.String() != "${UNCHANGED}; $(literal)\n"+root+"\nprotocol bytes\n" || errorOutput.Len() != 0 || *calls != 1 {
		t.Fatalf("saved launch changed literal settings or ran mise: %q / %s", &output, &errorOutput)
	}

	write(t, root, "openlune/manifest.yaml", manifest)
	before := fileMetadata(t, root)
	request.Confirm = approved
	progress = nil
	repeat, err := service.Apply(ctx, request)
	if err != nil || repeat != (application.Result{}) || *calls != 1 {
		t.Fatalf("repeat apply: %#v; calls=%d: %v", repeat, *calls, err)
	}

	if len(progress) != 0 {
		t.Fatal("unchanged reuse reported provisioning", progress)
	}

	assertMetadata(t, before, fileMetadata(t, root))
	verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
		RepositoryRoot: root,
		Client:         client.Copilot,
	})
	if err != nil || len(verified.Findings) != 0 {
		t.Fatalf("managed verify: %#v %v", verified, err)
	}

	recordPath := plan(t, planner, root, client.Copilot).MCP.Servers[0].RecordPath

	command := filepath.Join(filepath.Dir(recordPath), "data/installs/fixture/1/bin/server")
	if err := os.Remove(command); err != nil {
		t.Fatal(err)
	}

	output.Reset()
	if err := (mcp.Runner{Secrets: &launchSecrets{}}).Run(ctx, root, "managed", nil, &output, &errorOutput); err == nil || output.Len() != 0 || *calls != 1 {
		t.Fatalf("missing executable launched or acquired mise: %v", err)
	}

	if _, err := service.Apply(ctx, request); err == nil || *calls != 1 {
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

		// Windows directory listings can lag behind an entry's own metadata.
		info, err := os.Lstat(name)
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

	for name, metadata := range after {
		if before[name] != metadata {
			t.Errorf("%s: mode/size/time %q, was %q", name, metadata, before[name])
		}
	}

	for name := range before {
		if _, found := after[name]; !found {
			t.Errorf("%s: removed", name)
		}
	}

	if t.Failed() {
		t.Fatal("unchanged apply wrote files or directories")
	}
}

func TestMCPFailuresPublishNoConfiguration(t *testing.T) {
	t.Parallel()

	for _, scenario := range []string{"initial-refusal", "install-error", "collision", "edit-during-review", "edit-during-install"} {
		t.Run(scenario, func(t *testing.T) {
			root, planner := mcpFixture(t, managedManifest)
			script := workflowMise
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
			req := request(root, client.Copilot)
			var progress []application.ProvisioningProgress
			req.Progress = func(event application.ProvisioningProgress) {
				progress = append(progress, event)
			}
			req.Confirm = func(_ context.Context, _ planning.Result) (bool, error) {
				reviews++
				if scenario == "edit-during-review" && reviews == 1 {
					write(t, root, "openlune/manifest.yaml", []byte(strings.ReplaceAll(managedManifest, "--stdio", "--changed")))
				}

				return !(scenario == "initial-refusal" && reviews == 1), nil
			}
			if _, err := service.Apply(ctx, req); err == nil {
				t.Fatal("expected failure")
			}

			if scenario == "install-error" {
				last := progress[len(progress)-1]
				if !last.Done || last.Err == nil || last.Completed != 0 {
					t.Fatal("failed operation reported completion", progress)
				}
			}

			for _, name := range []string{mcp.LaunchPath, planning.OwnershipPath} {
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

type installFunc func(context.Context, provision.Installation, map[string]string) (string, error)

func (install installFunc) Install(ctx context.Context, installation provision.Installation, resolved map[string]string) (string, error) {
	return install(ctx, installation, resolved)
}

func (installFunc) PrepareCommand(context.Context, string, string) error {
	return fmt.Errorf("command preparation is not expected")
}

func TestInstallationUsesCallerDeadlineAndCancellation(t *testing.T) {
	t.Parallel()

	for _, withDeadline := range []bool{false, true} {
		t.Run(fmt.Sprintf("deadline=%t", withDeadline), func(t *testing.T) {
			root, planner := mcpFixture(t, managedManifest)
			applyContext := t.Context()
			if withDeadline {
				var stop context.CancelFunc
				applyContext, stop = context.WithTimeout(applyContext, time.Hour)
				defer stop()
			}

			applyContext, cancel := context.WithCancel(applyContext)
			defer cancel()
			called := false
			service := application.Service{
				Planner: planner,
				ProvisionerFor: func(string) (application.Provisioner, error) {
					return installFunc(func(installContext context.Context, _ provision.Installation, _ map[string]string) (string, error) {
						called = true
						deadline, limited := installContext.Deadline()
						want, wantLimited := applyContext.Deadline()
						if limited != wantLimited || !deadline.Equal(want) {
							t.Fatal("installation imposed a deadline different from the caller's")
						}

						cancel()

						return "", installContext.Err()
					}), nil
				},
			}

			result, err := service.Apply(applyContext, request(root, client.Copilot))
			if !called || !errors.Is(err, context.Canceled) || result.Installed != 0 || result.Changed != 0 {
				t.Fatalf("cancelled installation: %#v, %v", result, err)
			}

			for _, name := range []string{mcp.LaunchPath, planning.OwnershipPath, ".mcp.json"} {
				if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
					t.Fatalf("published %s after cancelled installation: %v", name, err)
				}
			}
		})
	}
}

type mutatingProvisioner struct {
	application.Provisioner
	mutate func()
}

func (service mutatingProvisioner) Install(ctx context.Context, installation provision.Installation, resolved map[string]string) (string, error) {
	result, err := service.Provisioner.Install(ctx, installation, resolved)
	service.mutate()

	return result, err
}

func TestExternalMCPPreservesUnrelatedJSONAndRejectsEdits(t *testing.T) {
	requirePOSIXFixture(t, "fixture executes /bin/cat or /bin/sh")

	t.Parallel()

	for _, id := range []client.ID{client.ClaudeCode, client.Copilot} {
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
			if _, err := service.Apply(ctx, request(root, id)); err == nil || !strings.Contains(err.Error(), "changed after OpenLune wrote it") {
				t.Fatalf("owned edit was not rejected: %v", err)
			}
		})
	}
}

func TestMultipleMCPServersShareInstallationsAndRetainRemovedResources(t *testing.T) {
	t.Parallel()

	second := strings.Replace(strings.SplitN(managedManifest, "mcp:\n", 2)[1], "  managed:", "  other:", 1)
	root, planner := mcpFixture(t, managedManifest+second)
	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	service := application.Service{
		Planner: planner,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			return provisioner, nil
		},
	}
	req := request(root, client.Copilot)
	var progress []application.ProvisioningProgress
	req.Progress = func(event application.ProvisioningProgress) {
		progress = append(progress, event)
	}
	result, err := service.Apply(ctx, req)
	if err != nil || result.Installed != 1 || *calls != 1 {
		t.Fatalf("multiple server workflow: %#v calls=%d %v", result, *calls, err)
	}

	if len(progress) != 2 || progress[0].Total != 1 || progress[1].Completed != 1 {
		t.Fatal("progress did not count recipes and distinct environments separately", progress)
	}

	shared := plan(t, planner, root, client.Copilot)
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
		Client:         client.Copilot,
	}); err == nil {
		t.Fatal("a new plan reused stale installation readiness")
	}

	if err := os.WriteFile(command, commandContent, 0700); err != nil {
		t.Fatal(err)
	}

	write(t, root, "openlune/manifest.yaml", []byte(managedManifest))
	removed, err := service.Apply(ctx, request(root, client.Copilot))
	if err != nil || removed.Installed != 0 || *calls != 1 {
		t.Fatalf("removal caused installs: %#v %v", removed, err)
	}

	if after := plan(t, planner, root, client.Copilot); len(after.Changes) != 0 || strings.Contains(string(read(t, root, ".mcp.json")), `"other"`) || strings.Contains(string(read(t, root, ".github/mcp.json")), `"other"`) {
		t.Fatalf("removed server's native entries were kept: %#v", after.Changes)
	}
}

func TestMCPUsesContainedManifestAliasAndInstallsChangedRecipe(t *testing.T) {
	t.Parallel()

	root, planner := mcpFixture(t, managedManifest)
	if err := os.Rename(filepath.Join(root, "openlune"), filepath.Join(root, "config")); err != nil {
		t.Fatal(err)
	}

	symlinkOrSkip(t, "config", filepath.Join(root, "openlune"))

	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	service := application.Service{
		Planner: planner,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			return provisioner, nil
		},
	}
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal(err)
	}

	before := plan(t, planner, root, client.Copilot).MCP.Servers[0].RecordPath
	changed := strings.ReplaceAll(managedManifest, "candidate-channel", "another-channel")
	write(t, root, "config/manifest.yaml", []byte(changed))
	preview := plan(t, planner, root, client.Copilot)
	if preview.MCP.Servers[0].Status != mcp.Install || *calls != 1 {
		t.Fatalf("changed recipe did not report installation offline: %#v; calls=%d", preview.MCP, *calls)
	}

	result, err := service.Apply(ctx, request(root, client.Copilot))
	if err != nil || result.Installed != 1 || result.Changed != 1 || *calls != 2 || before == preview.MCP.Servers[0].RecordPath {
		t.Fatalf("changed recipe did not get an independent installation and binding: %#v %v", result, err)
	}
}

func TestUnsafeMCPStorageFailsBeforeAcquisition(t *testing.T) {
	t.Parallel()

	root, planner := mcpFixture(t, managedManifest)
	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	if err := os.Mkdir(filepath.Join(root, ".openlune"), 0700); err != nil {
		t.Fatal(err)
	}

	outside := t.TempDir()
	symlinkOrSkip(t, outside, filepath.Join(root, ".openlune/provision"))

	service := application.Service{
		Planner: planner,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			return provisioner, nil
		},
	}
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err == nil || !strings.Contains(err.Error(), "symlink") || *calls != 0 {
		t.Fatalf("unsafe storage acquired mise: %v calls=%d", err, *calls)
	}

	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("unsafe storage was modified: %v %v", entries, err)
	}
}

func TestSameManifestMCPClientsShareNativeEntryInEitherOrder(t *testing.T) {
	requirePOSIXFixture(t, "fixture executes /bin/cat or /bin/sh")

	t.Parallel()

	for _, first := range []client.ID{client.Copilot, client.ClaudeCode} {
		for _, exposure := range []string{"", "    tools: [\"*\"]\n", "    tools: [one, \"*\"]\n"} {
			t.Run(fmt.Sprintf("%s/explicit=%t", first, exposure != ""), func(t *testing.T) {
				manifest := `version: "0.1"
mcp:
  echo:
    transport: stdio
    command: /bin/cat
    initialize:
      command: /bin/sh
      args: [-c, 'printf x >> init-count']
`
				manifest += exposure
				root, planner := mcpFixture(t, manifest)
				service := application.Service{Planner: planner}
				second := client.ClaudeCode
				if first == second {
					second = client.Copilot
				}

				if _, err := service.Apply(ctx, request(root, first)); err != nil {
					t.Fatal(err)
				}
				nativeBefore := read(t, root, ".mcp.json")
				if result, err := service.Apply(ctx, request(root, second)); err != nil || result.Initialized != 0 || result.InitializationReused != 1 {
					t.Fatalf("second client could not reuse identical declaration and initialization: %#v %v", result, err)
				}
				if !bytes.Equal(nativeBefore, read(t, root, ".mcp.json")) {
					t.Fatal("second client rewrote identical native entry")
				}

				for _, id := range []client.ID{first, second} {
					if result, err := service.Apply(ctx, request(root, id)); err != nil || result.Changed != 0 {
						t.Fatalf("repeat %s: %#v %v", id, result, err)
					}
				}

				write(t, root, "openlune/manifest.yaml", []byte(strings.Replace(manifest, "    command: /bin/cat", "    command: /bin/cat\n    args: [--changed]", 1)))
				if _, err := service.Apply(ctx, request(root, first)); err != nil {
					t.Fatalf("shared launch update failed: %v", err)
				}
				if result, err := service.Apply(ctx, request(root, second)); err != nil || result.Changed != 0 {
					t.Fatalf("second client failed shared update convergence: %#v %v", result, err)
				}
				if count := string(read(t, root, "init-count")); count != "x" {
					t.Fatalf("switching clients or changing launch args reran initialization: %q", count)
				}
			})
		}
	}
}

func TestManagedLaunchCommandLookupRepairAndVerification(t *testing.T) {
	t.Parallel()

	root, planner := mcpFixture(t, managedManifest)
	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	service := application.Service{
		Planner:        planner,
		ProvisionerFor: func(string) (application.Provisioner, error) { return provisioner, nil },
	}
	req := request(root, client.Copilot)
	if _, err := service.Apply(ctx, req); err != nil {
		t.Fatal(err)
	}
	changedManifest := strings.Replace(managedManifest, "command: server", "command: alternate", 1)
	write(t, root, "openlune/manifest.yaml", []byte(changedManifest))
	changed := plan(t, planner, root, client.Copilot)
	if !changed.MCP.Servers[0].LaunchPending || changed.MCP.Servers[0].Status != mcp.Reuse {
		t.Fatal("command discovery was conflated with tool installation")
	}
	result, err := service.Apply(ctx, req)
	if err != nil || result.Installed != 0 || *calls != 2 {
		t.Fatalf("launch command change = %+v calls=%d %v", result, *calls, err)
	}
	recordPath := plan(t, planner, root, client.Copilot).MCP.Servers[0].RecordPath
	entries, err := os.ReadDir(filepath.Join(filepath.Dir(recordPath), "commands"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("saved command lookups = %v %v", entries, err)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(recordPath), "commands", entries[0].Name())); err != nil {
		t.Fatal(err)
	}
	verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
		RepositoryRoot: root,
		Client:         client.Copilot,
	})
	if err != nil || len(verified.Findings) != 1 || !strings.Contains(verified.Findings[0].Message, "launch command is not prepared yet") {
		t.Fatalf("missing lookup reported ready: %+v %v", verified.Findings, err)
	}
	if result, err := service.Apply(ctx, req); err != nil || result.Installed != 0 || *calls != 3 {
		t.Fatalf("lookup repair = %+v calls=%d %v", result, *calls, err)
	}
}

func TestUnfinishedInstallationIsReviewedAndInstalledAgain(t *testing.T) {
	t.Parallel()

	root, planner := mcpFixture(t, managedManifest)
	provisioner, _ := workflowProvisioner(t, root, workflowMise)
	service := application.Service{
		Planner: planner,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			return provisioner, nil
		},
	}

	recordPath := plan(t, planner, root, client.Copilot).MCP.Servers[0].RecordPath
	if err := os.MkdirAll(filepath.Dir(recordPath), 0700); err != nil {
		t.Fatal(err)
	}

	// First an installation that never finished, then an applied one whose
	// record went missing.
	for range 2 {
		review := plan(t, planner, root, client.Copilot).MCP.Servers[0]
		if review.Status != mcp.Install || review.RecordPath != recordPath {
			t.Fatalf("unfinished installation review: %#v", review)
		}

		if result, err := service.Apply(ctx, request(root, client.Copilot)); err != nil || result.Installed != 1 {
			t.Fatalf("unfinished installation apply: %#v %v", result, err)
		}

		if review := plan(t, planner, root, client.Copilot).MCP.Servers[0]; review.Status != mcp.Reuse {
			t.Fatalf("replaced installation review: %#v", review)
		}

		if err := os.Remove(recordPath); err != nil {
			t.Fatal(err)
		}
	}
}

func TestManagedLaunchReversionReviewsReusedExistingInstallations(t *testing.T) {
	t.Parallel()

	manifest := strings.Replace(managedManifest, "    args: [--stdio]", "    args: [--stdio]\n    initialize:\n      command: server\n      env: {LITERAL: initializer-value}", 1)
	root, planner := mcpFixture(t, manifest)
	provisioner, calls := workflowProvisioner(t, root, workflowMise)
	baseline := provision.Recipe{
		Tools: []mise.ToolRequirement{{
			Tool:           "fixture",
			VersionRequest: "candidate-channel",
		}},
		Launch: provision.LaunchSpec{
			Command:     "server",
			Arguments:   []string{"--stdio"},
			Environment: map[string]string{"LITERAL": "${UNCHANGED}; $(literal)"},
		},
	}

	installation, err := provision.NewInstallation(baseline)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := provisioner.Install(ctx, installation, nil); err != nil {
		t.Fatal(err)
	}

	service := application.Service{
		Planner: planner,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			return provisioner, nil
		},
	}
	if result, err := service.Apply(ctx, request(root, client.Copilot)); err != nil || result.Installed != 0 || result.Initialized != 1 {
		t.Fatalf("initial existing installation apply: %#v %v", result, err)
	}
	selected := plan(t, planner, root, client.Copilot).MCP.Servers[0].RecordPath
	acquisitions := *calls

	for _, changed := range []bool{true, false} {
		currentManifest := manifest
		wantArgument, wantEnvironment := "--stdio", "${UNCHANGED}; $(literal)"
		if changed {
			currentManifest = strings.Replace(currentManifest, "args: [--stdio]", "args: [--changed]", 1)
			currentManifest = strings.Replace(currentManifest, "${UNCHANGED}; $(literal)", "changed-value", 1)
			wantArgument, wantEnvironment = "--changed", "changed-value"
		}
		write(t, root, "openlune/manifest.yaml", []byte(currentManifest))
		review := plan(t, planner, root, client.Copilot).MCP.Servers[0]
		if review.Status != mcp.Reuse || !review.LaunchChanged || review.RecordPath != selected || review.Launch.Arguments[0] != wantArgument || review.Launch.Environment["LITERAL"] != wantEnvironment {
			t.Fatalf("launch change/reversion hid desired launch or selected another installation: %#v", review)
		}
		if result, err := service.Apply(ctx, request(root, client.Copilot)); err != nil || result.Installed != 0 || result.Initialized != 0 || result.InitializationReused != 1 || *calls != acquisitions {
			t.Fatalf("launch change/reversion repeated preparation: %#v %v calls=%d", result, err, *calls)
		}
		if repeat := plan(t, planner, root, client.Copilot).MCP.Servers[0]; repeat.LaunchChanged || repeat.RecordPath != selected {
			t.Fatalf("applied launch did not converge: %#v", repeat)
		}
	}
}
