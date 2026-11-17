package application_test

import (
	"bytes"
	"context"
	"crypto/sha256"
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
	if err := mise.CheckPlatform(); err != nil {
		t.Skip(err)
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
	if err := mcp.Run(ctx, root, "managed", strings.NewReader("protocol bytes\n"), &output, &errorOutput); err != nil {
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
	if err := mcp.Run(ctx, root, "managed", nil, &output, &errorOutput); err == nil || output.Len() != 0 || *calls != 1 {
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

type installFunc func(context.Context, provision.Installation) (string, error)

func (install installFunc) Install(ctx context.Context, installation provision.Installation) (string, error) {
	return install(ctx, installation)
}

func TestInstallationUsesCallerDeadlineAndCancellation(t *testing.T) {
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
					return installFunc(func(installContext context.Context, _ provision.Installation) (string, error) {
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

func (service mutatingProvisioner) Install(ctx context.Context, installation provision.Installation) (string, error) {
	result, err := service.Provisioner.Install(ctx, installation)
	service.mutate()

	return result, err
}

func TestExternalMCPPreservesUnrelatedJSONAndRejectsEdits(t *testing.T) {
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
			if _, err := service.Apply(ctx, request(root, id)); err == nil || !strings.Contains(err.Error(), "locally modified") {
				t.Fatalf("owned edit was not rejected: %v", err)
			}
		})
	}
}

func TestMultipleMCPServersShareInstallationsAndRetainRemovedResources(t *testing.T) {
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
	before := fileMetadata(t, root)
	removed, err := service.Apply(ctx, request(root, client.Copilot))
	if err != nil || removed != (application.Result{}) || *calls != 1 {
		t.Fatalf("removal caused writes or installs: %#v %v", removed, err)
	}

	assertMetadata(t, before, fileMetadata(t, root))
	after := plan(t, planner, root, client.Copilot)
	if len(after.Retained) != 2 || after.Retained[0] != ".github/mcp.json#/mcpServers/other" || after.Retained[1] != ".mcp.json#/mcpServers/other" {
		t.Fatalf("removed native entry was discarded: %#v", after.Retained)
	}
}

func TestMCPUsesContainedManifestAliasAndInstallsChangedRecipe(t *testing.T) {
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
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err == nil || !strings.Contains(err.Error(), "symlink") || *calls != 0 {
		t.Fatalf("unsafe storage acquired mise: %v calls=%d", err, *calls)
	}

	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("unsafe storage was modified: %v %v", entries, err)
	}
}

func TestSameManifestMCPClientsShareNativeEntryInEitherOrder(t *testing.T) {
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

func TestExistingMCPNativeEntriesUpgradeWithoutLosingOwnership(t *testing.T) {
	for _, first := range []client.ID{client.Copilot, client.ClaudeCode} {
		t.Run(string(first), func(t *testing.T) {
			root, planner := mcpFixture(t, "version: \"0.1\"\nmcp:\n  echo:\n    transport: stdio\n    command: /bin/cat\n")
			service := application.Service{Planner: planner}
			if _, err := service.Apply(ctx, request(root, first)); err != nil {
				t.Fatal(err)
			}

			// Recreate the previous adapter output and its original ownership hash.
			var native map[string]map[string]map[string]any
			if err := json.Unmarshal(read(t, root, ".mcp.json"), &native); err != nil {
				t.Fatal(err)
			}
			entry := native["mcpServers"]["echo"]
			if first == client.Copilot {
				entry["type"] = "local"
			} else {
				delete(entry, "tools")
			}
			entryContent, _ := json.Marshal(entry)
			nativeContent, _ := json.Marshal(native)
			write(t, root, ".mcp.json", nativeContent)
			var ownership planning.Ownership
			if err := json.Unmarshal(read(t, root, planning.OwnershipPath), &ownership); err != nil {
				t.Fatal(err)
			}
			for index := range ownership.Records {
				if ownership.Records[index].Path == ".mcp.json" {
					ownership.Records[index].SHA256 = sha256.Sum256(entryContent)
				}
			}
			ownershipContent, _ := json.Marshal(ownership)
			write(t, root, planning.OwnershipPath, ownershipContent)

			second := client.ClaudeCode
			if second == first {
				second = client.Copilot
			}
			if _, err := service.Apply(ctx, request(root, second)); err != nil {
				t.Fatalf("existing entry transition: %v", err)
			}
			if result, err := service.Apply(ctx, request(root, first)); err != nil || result.Changed != 0 {
				t.Fatalf("original owner convergence: %#v %v", result, err)
			}
		})
	}
}

func TestManagedLaunchCommandLookupRepairAndVerification(t *testing.T) {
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
	if err != nil || len(verified.Findings) != 1 || !strings.Contains(verified.Findings[0].Message, "launch command preparation pending") {
		t.Fatalf("missing lookup reported ready: %+v %v", verified.Findings, err)
	}
	if result, err := service.Apply(ctx, req); err != nil || result.Installed != 0 || *calls != 3 {
		t.Fatalf("lookup repair = %+v calls=%d %v", result, *calls, err)
	}
}

func TestManagedLaunchReversionReviewsReusedExistingInstallations(t *testing.T) {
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

	// The former identity created two environments for launch-only variations.
	// Preserve both and ensure apply keeps the selected environment on reversion.
	for _, changed := range []bool{false, true} {
		recipe := baseline
		if changed {
			recipe.Launch.Arguments = []string{"--changed"}
			recipe.Launch.Environment = map[string]string{"LITERAL": "changed-value"}
		}
		installation, err := provision.NewInstallation(recipe)
		if err != nil {
			t.Fatal(err)
		}
		installation.FormatVersion = 1
		if _, err := provisioner.Install(ctx, installation); err != nil {
			t.Fatal(err)
		}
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
