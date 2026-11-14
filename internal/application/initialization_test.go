package application_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/verification"
)

type initializationFileSnapshot struct {
	Content string
	Mode    fs.FileMode
	ModTime int64
}

func treeSnapshot(t *testing.T, root string) map[string]initializationFileSnapshot {
	t.Helper()
	files := make(map[string]initializationFileSnapshot)
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}

		if entry.IsDir() {
			return nil
		}

		content, err := os.ReadFile(name)
		if err != nil {
			return err
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}

		files[name] = initializationFileSnapshot{
			Content: string(content),
			Mode:    info.Mode(),
			ModTime: info.ModTime().UnixNano(),
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

func sameSnapshot(left, right map[string]initializationFileSnapshot) bool {
	return reflect.DeepEqual(left, right)
}

const initializerScript = `#!/bin/sh
set -eu
printf 'run\n' >> runs
printf '%s\n' "$PWD" "$MODE" "$1" "$2" "$3" > effects
case "$MODE" in
 fail) exit 19 ;;
 wait) printf 'ready\n'; exec /bin/sleep 600 ;;
 edit) printf '\ninstructions: {source: changed.md}\n' >> openlune/manifest.yaml ;;
esac
`

func externalInitializer(t *testing.T) (string, planning.Service) {
	t.Helper()
	root, planner := mcpFixture(t, "version: \"0.1\"\nmcp: {}\n")
	write(t, root, "initializer", []byte(initializerScript))
	if err := os.Chmod(filepath.Join(root, "initializer"), 0700); err != nil {
		t.Fatal(err)
	}

	setInitializerManifest(t, root, "openlune/manifest.yaml", "copilot-index", "success")

	return root, planner
}

func setInitializerManifest(t *testing.T, root, manifestPath, name, mode string) {
	t.Helper()
	content := fmt.Sprintf(`version: "0.1"
mcp:
  index:
    name: %s
    transport: stdio
    command: /bin/cat
    env: {MODE: server}
    initialize:
      command: %q
      args: ["", '${literal}', 'a; $(literal)']
      env: {MODE: %s}
`, name, filepath.Join(root, "initializer"), mode)
	write(t, root, manifestPath, []byte(content))
}

func TestInitializationApplyReuseAndSecondClient(t *testing.T) {
	root, planner := externalInitializer(t)
	service := application.Service{Planner: planner}
	req := request(root, client.CopilotCLI)
	var reviews int

	req.Confirm = func(ctx context.Context, plan planning.Result) (bool, error) {
		reviews++
		initializer := plan.MCP.Servers[0].Initialization
		if initializer == nil || initializer.Inputs == nil || initializer.Requirement != initialization.Fresh {
			t.Fatalf("missing fresh concrete initialization preview: %#v", initializer)
		}

		if _, err := os.Stat(filepath.Join(root, "runs")); !os.IsNotExist(err) {
			t.Fatal("initializer ran before review")
		}

		return true, nil
	}

	result, err := service.Apply(t.Context(), req)
	if err != nil || result.Initialized != 1 || result.InitializationReused != 0 || reviews != 1 {
		t.Fatalf("fresh apply = %#v, %v (%d reviews)", result, err, reviews)
	}

	effects, err := os.ReadFile(filepath.Join(root, "effects"))
	if err != nil || !strings.HasSuffix(string(effects), "\nsuccess\n\n${literal}\na; $(literal)\n") {
		t.Fatalf("arguments or overlay changed: %q, %v", effects, err)
	}

	req.Confirm = func(context.Context, planning.Result) (bool, error) { return true, nil }
	before := treeSnapshot(t, root)
	result, err = service.Apply(t.Context(), req)
	if err != nil || result.Initialized != 0 || result.InitializationReused != 1 || result.Changed != 0 {
		t.Fatalf("unchanged apply = %#v, %v", result, err)
	}

	if !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatal("unchanged initialization apply wrote files")
	}

	canonicalRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	var protocol strings.Builder

	if err := mcp.Run(t.Context(), canonicalRoot, "index", strings.NewReader("protocol bytes\n"), &protocol, nil); err != nil {
		t.Fatal(err)
	}

	if protocol.String() != "protocol bytes\n" || !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatal("saved MCP launch initialized, wrote files or changed protocol output")
	}

	verifier := verification.Service{Planner: planner}
	verified, err := verifier.Verify(t.Context(), verification.Request{
		RepositoryRoot: root,
		Client:         client.CopilotCLI,
	})
	if err != nil || len(verified.Findings) != 0 {
		t.Fatalf("verify successful initialization = %#v, %v", verified, err)
	}

	setInitializerManifest(t, root, "openlune/claude.yaml", "claude-index", "success")
	req.Client = client.ClaudeCode
	req.ManifestPath = "openlune/claude.yaml"
	result, err = service.Apply(t.Context(), req)
	if err != nil || result.Initialized != 0 || result.InitializationReused != 1 {
		t.Fatalf("second client = %#v, %v", result, err)
	}

	runs, err := os.ReadFile(filepath.Join(root, "runs"))
	if err != nil || string(runs) != "run\n" {
		t.Fatalf("second client repeated initialization: %q, %v", runs, err)
	}

	setInitializerManifest(t, root, "openlune/claude.yaml", "claude-index", "changed")
	req.InitializationDecisions = map[string]initialization.Decision{"index": initialization.Rerun}
	if _, err := service.Apply(t.Context(), req); err == nil || !strings.Contains(err.Error(), "initialization inputs") {
		t.Fatalf("clients with different initialization requirements agreed: %v", err)
	}
}

func TestInitializationFailureRetryAndRerun(t *testing.T) {
	root, planner := externalInitializer(t)
	setInitializerManifest(t, root, "openlune/manifest.yaml", "copilot-index", "fail")
	service := application.Service{Planner: planner}
	req := request(root, client.CopilotCLI)

	result, err := service.Apply(t.Context(), req)
	if err == nil || result.Initialized != 0 || !strings.Contains(err.Error(), "no MCP launch bindings") {
		t.Fatalf("failed initialization apply = %#v, %v", result, err)
	}

	assertNoInitializationPublication(t, root)
	name, _ := initialization.AttemptPath("index")
	content, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}

	attempt, err := initialization.DecodeAttempt(content)
	if err != nil || attempt.Status != initialization.Failed {
		t.Fatalf("failed attempt = %#v, %v", attempt, err)
	}

	before := treeSnapshot(t, root)
	if _, err := service.Apply(t.Context(), req); err == nil || !strings.Contains(err.Error(), "--retry-init") {
		t.Fatalf("ordinary approval retried failure: %v", err)
	}

	if !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatal("implicit retry changed files")
	}

	setInitializerManifest(t, root, "openlune/manifest.yaml", "copilot-index", "success")
	req.InitializationDecisions = map[string]initialization.Decision{"index": initialization.Retry}
	result, err = service.Apply(t.Context(), req)
	if err != nil || result.Initialized != 1 {
		t.Fatalf("explicit retry = %#v, %v", result, err)
	}

	setInitializerManifest(t, root, "openlune/manifest.yaml", "copilot-index", "changed")
	req.InitializationDecisions = nil
	before = treeSnapshot(t, root)
	if _, err := service.Apply(t.Context(), req); err == nil || !strings.Contains(err.Error(), "--rerun-init") {
		t.Fatalf("ordinary approval reran changed inputs: %v", err)
	}

	if !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatal("implicit rerun changed files")
	}

	req.InitializationDecisions = map[string]initialization.Decision{"index": initialization.Rerun}
	result, err = service.Apply(t.Context(), req)
	if err != nil || result.Initialized != 1 {
		t.Fatalf("explicit rerun = %#v, %v", result, err)
	}
}

type cancelInitializer struct{ cancel context.CancelFunc }

func (writer cancelInitializer) Write(content []byte) (int, error) {
	writer.cancel()

	return len(content), nil
}

func TestInitializationCancellationAndInputRecheck(t *testing.T) {
	for _, mode := range []string{"wait", "edit"} {
		t.Run(mode, func(t *testing.T) {
			root, planner := externalInitializer(t)
			setInitializerManifest(t, root, "openlune/manifest.yaml", "copilot-index", mode)
			write(t, root, "openlune/changed.md", []byte("Changed by initializer.\n"))
			service := application.Service{Planner: planner}
			req := request(root, client.CopilotCLI)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			if mode == "wait" {
				req.InitializerOutput = cancelInitializer{cancel: cancel}
			}

			_, err := service.Apply(ctx, req)
			if err == nil {
				t.Fatal("cancellation or changed inputs allowed publication")
			}

			if mode == "wait" && !errors.Is(err, context.Canceled) {
				t.Fatalf("lost cancellation: %v", err)
			}

			assertNoInitializationPublication(t, root)
		})
	}
}

func assertNoInitializationPublication(t *testing.T, root string) {
	t.Helper()
	for _, name := range []string{".mcp.json", mcp.LaunchPath, planning.OwnershipPath, "openlune/openlune.lock"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatalf("initializer failure published %s: %v", name, err)
		}
	}
}

func TestManagedInitializationPreparationReviewAndOfflineReuse(t *testing.T) {
	manifest := strings.Replace(managedManifest, "    args: [--stdio]", "    args: [--stdio]\n    initialize:\n      command: indexer\n      args: [init]\n      env: {MODE: selected}", 1)
	script := strings.Replace(workflowMise, "chmod 700", `cat > "$toolroot/bin/indexer" <<'INDEXER'
#!/bin/sh
printf '%s\n' "$MODE" > initialized
INDEXER
  chmod 700 "$toolroot/bin/indexer"
  chmod 700`, 1)
	script = strings.Replace(script, "which) printf '%s/bin/server' \"$toolroot\"", "which) printf '%s/bin/%s' \"$toolroot\" \"$2\"", 1)
	root, planner := mcpFixture(t, manifest)
	provisioner, calls := workflowProvisioner(t, root, script)
	service := application.Service{
		Planner: planner,
		ProvisionerFor: func(string) (application.Provisioner, error) {
			return provisioner, nil
		},
	}
	req := request(root, client.CopilotCLI)
	var reviews []bool

	req.Confirm = func(ctx context.Context, plan planning.Result) (bool, error) {
		initializer := plan.MCP.Servers[0].Initialization
		reviews = append(reviews, initializer.Inputs != nil)
		if _, err := os.Stat(filepath.Join(root, "initialized")); !os.IsNotExist(err) {
			t.Fatal("managed initialization ran before approval")
		}

		return true, nil
	}

	result, err := service.Apply(t.Context(), req)
	if err != nil || result.Initialized != 1 || len(reviews) != 1 || reviews[0] {
		t.Fatalf("managed initialization = %#v, %v; reviews %v", result, err, reviews)
	}

	content, err := os.ReadFile(filepath.Join(root, "initialized"))
	if err != nil || string(content) != "selected\n" {
		t.Fatalf("managed initializer environment = %q, %v", content, err)
	}

	beforeCalls := *calls
	before := treeSnapshot(t, root)
	req.Confirm = func(context.Context, planning.Result) (bool, error) { return true, nil }
	result, err = service.Apply(t.Context(), req)
	if err != nil || result.Initialized != 0 || result.InitializationReused != 1 || *calls != beforeCalls {
		t.Fatalf("offline managed repeat = %#v, %v; mise acquisitions %d -> %d", result, err, beforeCalls, *calls)
	}

	if !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatal("managed repeat wrote files")
	}

	// Restoring missing command lookup metadata discovers a reusable success.
	// It must not ask for another execution approval or repeat initializer effects.
	lookups, err := filepath.Glob(filepath.Join(root, ".openlune", "provision", "installations", "*", "commands", "*.json"))
	if err != nil || len(lookups) != 1 {
		t.Fatalf("initializer lookup files = %v, %v", lookups, err)
	}

	if err := os.Remove(lookups[0]); err != nil {
		t.Fatal(err)
	}

	approvalCount := 0
	req.Confirm = func(context.Context, planning.Result) (bool, error) {
		approvalCount++

		return approvalCount == 1, nil
	}

	result, err = service.Apply(t.Context(), req)
	if err != nil || result.InitializationReused != 1 || result.Initialized != 0 || approvalCount != 1 {
		t.Fatalf("restored lookup repeated approval or initialization: %#v, %v; approvals %d", result, err, approvalCount)
	}

	beforeCalls = *calls
	req.Confirm = func(context.Context, planning.Result) (bool, error) { return true, nil }

	// Changing only initialization does not change the installation identity.
	manifest = strings.Replace(manifest, "MODE: selected", "MODE: changed", 1)
	write(t, root, "openlune/manifest.yaml", []byte(manifest))
	req.InitializationDecisions = map[string]initialization.Decision{"managed": initialization.Rerun}
	result, err = service.Apply(t.Context(), req)
	if err != nil || result.Initialized != 1 || result.Installed != 0 || *calls != beforeCalls {
		t.Fatalf("initialization-only change reinstalled or queried mise: %#v, %v", result, err)
	}

}

func TestManagedInitializationStopsPublication(t *testing.T) {
	for _, mode := range []string{"decline", "failure", "cancel", "review edit"} {
		t.Run(mode, func(t *testing.T) {
			manifest := strings.Replace(managedManifest, "    args: [--stdio]", "    args: [--stdio]\n    initialize: {command: indexer}", 1)
			body := "printf 'effect\\n' > initialized\nexit 23"
			if mode == "cancel" {
				body = "printf 'ready\\n'\nexec /bin/sleep 600"
			}

			script := strings.Replace(workflowMise, "chmod 700", `cat > "$toolroot/bin/indexer" <<'INDEXER'
#!/bin/sh
`+body+`
INDEXER
  chmod 700 "$toolroot/bin/indexer"
  chmod 700`, 1)
			script = strings.Replace(script, "which) printf '%s/bin/server' \"$toolroot\"", "which) printf '%s/bin/%s' \"$toolroot\" \"$2\"", 1)
			root, planner := mcpFixture(t, manifest)
			provisioner, _ := workflowProvisioner(t, root, script)
			service := application.Service{
				Planner: planner,
				ProvisionerFor: func(string) (application.Provisioner, error) {
					return provisioner, nil
				},
			}
			req := request(root, client.CopilotCLI)
			req.Confirm = func(ctx context.Context, plan planning.Result) (bool, error) {
				if mode == "decline" {
					return false, nil
				}

				if mode == "review edit" {
					write(t, root, "openlune/manifest.yaml", []byte(strings.Replace(manifest, "command: indexer", "command: server", 1)))
				}

				return true, nil
			}

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()

			if mode == "cancel" {
				req.InitializerOutput = cancelInitializer{cancel: cancel}
			}

			result, err := service.Apply(ctx, req)
			wantInstalled := 1

			if mode == "decline" || mode == "review edit" {
				wantInstalled = 0
			}

			if err == nil || result.Installed != wantInstalled || result.Initialized != 0 {
				t.Fatalf("initializer %s did not stop publication after installation: %#v, %v", mode, result, err)
			}

			assertNoInitializationPublication(t, root)
			name, _ := initialization.AttemptPath("managed")
			if mode == "decline" || mode == "review edit" {
				if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
					t.Fatal("initializer executed without concrete approval or after reviewed inputs changed")
				}
			} else {
				attempt, err := initialization.DecodeAttempt(read(t, root, name))
				if err != nil || attempt.Status != initialization.Failed {
					t.Fatalf("unsuccessful managed attempt = %#v, %v", attempt, err)
				}
			}
		})
	}
}

func TestInitializationKeepsCompletedSuccessBeforeLaterFailure(t *testing.T) {
	root, planner := externalInitializer(t)
	manifest := string(read(t, root, "openlune/manifest.yaml"))
	manifest = strings.Replace(manifest, "  index:", "  first:", 1)
	manifest += fmt.Sprintf(`  last:
    name: last-index
    transport: stdio
    command: /bin/cat
    initialize:
      command: %q
      args: ["", '${literal}', 'a; $(literal)']
      env: {MODE: fail}
`, filepath.Join(root, "initializer"))
	write(t, root, "openlune/manifest.yaml", []byte(manifest))
	service := application.Service{Planner: planner}
	req := request(root, client.CopilotCLI)
	result, err := service.Apply(t.Context(), req)
	if err == nil || result.Initialized != 1 || !strings.Contains(err.Error(), "1 initializer(s) completed") {
		t.Fatalf("multiple initializer failure = %#v, %v", result, err)
	}

	assertNoInitializationPublication(t, root)
	manifest = strings.Replace(manifest, "MODE: fail", "MODE: success", 1)
	write(t, root, "openlune/manifest.yaml", []byte(manifest))
	req.InitializationDecisions = map[string]initialization.Decision{"last": initialization.Retry}
	result, err = service.Apply(t.Context(), req)
	if err != nil || result.Initialized != 1 || result.InitializationReused != 1 {
		t.Fatalf("explicit retry did not retain earlier success: %#v, %v", result, err)
	}
}

func TestExternalInitializationInheritedEnvironmentReuseAndReview(t *testing.T) {
	root, planner := externalInitializer(t)
	service := application.Service{Planner: planner}
	req := request(root, client.CopilotCLI)
	t.Setenv("TERM_SESSION_ID", "first-session")
	if _, err := service.Apply(t.Context(), req); err != nil {
		t.Fatal(err)
	}

	t.Setenv("TERM_SESSION_ID", "next-session")
	before := treeSnapshot(t, root)
	result, err := service.Apply(t.Context(), req)
	if err != nil || result.InitializationReused != 1 || result.Initialized != 0 || !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatalf("inherited session change did not converge without writes: %#v, %v", result, err)
	}

	// The full environment remains review-sensitive even when it is absent from reuse identity.
	req.Confirm = func(context.Context, planning.Result) (bool, error) {
		t.Setenv("TERM_SESSION_ID", "changed-during-review")

		return true, nil
	}
	if _, err := service.Apply(t.Context(), req); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("environment change during approval was accepted: %v", err)
	}

	if !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatal("changed reviewed environment wrote files or ran initialization")
	}

	// A server override shadowed by init.env does not change initializer effects.
	manifest := string(read(t, root, "openlune/manifest.yaml"))
	write(t, root, "openlune/manifest.yaml", []byte(strings.Replace(manifest, "MODE: server", "MODE: other-server", 1)))
	req.Confirm = func(context.Context, planning.Result) (bool, error) { return true, nil }
	result, err = service.Apply(t.Context(), req)
	if err != nil || result.InitializationReused != 1 || result.Initialized != 0 {
		t.Fatalf("shadowed server environment repeated initialization: %#v, %v", result, err)
	}
}

func TestLegacyInitializationReuseUpgradesWithoutExecution(t *testing.T) {
	t.Setenv("TERM_SESSION_ID", "legacy-session")
	root, planner := externalInitializer(t)
	service := application.Service{Planner: planner}
	req := request(root, client.CopilotCLI)
	if _, err := service.Apply(t.Context(), req); err != nil {
		t.Fatal(err)
	}

	plan, err := planner.Plan(t.Context(), planning.Request{
		RepositoryRoot: root,
		Client:         client.CopilotCLI,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Reproduce the original version-1 encoding, which had no serverEnvironment field.
	inputs := *plan.MCP.Servers[0].Initialization.Inputs
	inputs.ServerEnvironment = nil
	content, err := json.Marshal(struct {
		Version int                   `json:"version"`
		Inputs  initialization.Inputs `json:"inputs"`
	}{
		Version: 1,
		Inputs:  inputs,
	})
	if err != nil {
		t.Fatal(err)
	}

	legacy := initialization.Attempt{
		FormatVersion: 1,
		ServerID:      "index",
		InputDigest:   fmt.Sprintf("%x", sha256.Sum256(content)),
		Status:        initialization.Succeeded,
	}
	content, err = legacy.Encode()
	if err != nil {
		t.Fatal(err)
	}

	name, _ := initialization.AttemptPath("index")
	write(t, root, name, content)
	before := treeSnapshot(t, root)
	t.Setenv("TERM_SESSION_ID", "different-session")
	if _, err := service.Apply(t.Context(), req); err == nil || !strings.Contains(err.Error(), "saved digest cannot prove reuse") {
		t.Fatalf("unprovable legacy reuse lacked a compatibility explanation: %v", err)
	}

	if !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatal("unprovable legacy reuse changed files or executed initialization")
	}

	t.Setenv("TERM_SESSION_ID", "legacy-session")
	if _, err := planner.Plan(t.Context(), planning.Request{RepositoryRoot: root, Client: client.CopilotCLI}); err != nil {
		t.Fatal(err)
	}

	verifier := verification.Service{Planner: planner}
	if verified, err := verifier.Verify(t.Context(), verification.Request{RepositoryRoot: root, Client: client.CopilotCLI}); err != nil || len(verified.Findings) != 0 {
		t.Fatalf("legacy verify: %#v, %v", verified, err)
	}

	if !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatal("plan or verify upgraded legacy state")
	}

	result, err := service.Apply(t.Context(), req)
	if err != nil || result.InitializationReused != 1 || result.Initialized != 0 {
		t.Fatalf("legacy upgrade apply: %#v, %v", result, err)
	}

	attempt, err := initialization.DecodeAttempt(read(t, root, name))
	if err != nil || attempt.FormatVersion != 3 || string(read(t, root, "runs")) != "run\n" {
		t.Fatalf("legacy success reran or did not upgrade: %#v, %v", attempt, err)
	}

	t.Setenv("TERM_SESSION_ID", "after-upgrade")
	before = treeSnapshot(t, root)
	result, err = service.Apply(t.Context(), req)
	if err != nil || result.InitializationReused != 1 || !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatalf("upgraded success did not converge: %#v, %v", result, err)
	}
}

func TestExternalServerAndInitializerEffectivePath(t *testing.T) {
	for _, separateInitializerPath := range []bool{false, true} {
		t.Run(fmt.Sprintf("initializer override %v", separateInitializerPath), func(t *testing.T) {
			root, planner := externalInitializer(t)
			root, err := filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}

			for _, name := range []string{"inherited", "server", "init-tools"} {
				directory := filepath.Join(root, name)
				if err := os.Mkdir(directory, 0700); err != nil {
					t.Fatal(err)
				}

				program := fmt.Sprintf("#!/bin/sh\ncase \"$1\" in init) printf '%%s\\n' %q \"$PATH\" \"$LITERAL\" > initialized ;; *) printf '%%s\\n' %q ;; esac\n", name, name)
				if err := os.WriteFile(filepath.Join(directory, "indexer"), []byte(program), 0700); err != nil {
					t.Fatal(err)
				}
			}

			t.Setenv("PATH", filepath.Join(root, "inherited"))
			// Relative PATH entries are interpreted from the repository root, just as the child runs.
			manifest := `version: "0.1"
mcp:
  index:
    transport: stdio
    command: indexer
    env:
      PATH: server
      LITERAL: '${literal}; $(unchanged)'
    initialize:
      command: indexer
      args: [init]
`
			initializerName := "server"
			if separateInitializerPath {
				manifest += "      env: {PATH: init-tools}\n"
				initializerName = "init-tools"
			}

			write(t, root, "openlune/manifest.yaml", []byte(manifest))
			before := treeSnapshot(t, root)
			plan, err := planner.Plan(t.Context(), planning.Request{
				RepositoryRoot: root,
				Client:         client.CopilotCLI,
			})
			if err != nil {
				t.Fatal(err)
			}

			server := plan.MCP.Servers[0]
			if server.External.Command != filepath.Join(root, "server", "indexer") || server.Initialization.Inputs.Executable != filepath.Join(root, initializerName, "indexer") {
				t.Fatalf("inconsistent effective command selection: %#v / %#v", server.External, server.Initialization.Inputs)
			}

			verifier := verification.Service{Planner: planner}
			if _, err := verifier.Verify(t.Context(), verification.Request{RepositoryRoot: root, Client: client.CopilotCLI}); err != nil {
				t.Fatal(err)
			}

			if !sameSnapshot(before, treeSnapshot(t, root)) {
				t.Fatal("plan or verify wrote files or executed a command")
			}

			service := application.Service{Planner: planner}
			if result, err := service.Apply(t.Context(), request(root, client.CopilotCLI)); err != nil || result.Initialized != 1 {
				t.Fatalf("effective PATH apply: %#v, %v", result, err)
			}

			if got := string(read(t, root, "initialized")); got != initializerName+"\n"+initializerName+"\n${literal}; $(unchanged)\n" {
				t.Fatalf("initializer did not receive effective literal environment: %q", got)
			}

			t.Setenv("PATH", "")
			var output strings.Builder
			if err := mcp.Run(t.Context(), root, "index", nil, &output, nil); err != nil || output.String() != "server\n" {
				t.Fatalf("launch did not use saved server executable: %q, %v", &output, err)
			}
		})
	}
}

func TestExternalRelativeInitializerAndServerCommands(t *testing.T) {
	root, planner := externalInitializer(t)
	declaredExecutable := filepath.Join(root, "initializer")
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	manifest := string(read(t, root, "openlune/manifest.yaml"))
	manifest = strings.ReplaceAll(manifest, declaredExecutable, "./initializer")
	manifest = strings.Replace(manifest, "command: /bin/cat", "command: ./initializer", 1)
	write(t, root, "openlune/manifest.yaml", []byte(manifest))

	service := application.Service{Planner: planner}
	req := request(root, client.CopilotCLI)
	req.Confirm = func(_ context.Context, plan planning.Result) (bool, error) {
		server := plan.MCP.Servers[0]
		want := filepath.Join(root, "initializer")

		if server.External.Command != want || server.Initialization.Inputs.Executable != want {
			t.Fatalf("relative commands not checked against project: %#v", server)
		}

		return true, nil
	}

	result, err := service.Apply(t.Context(), req)
	if err != nil || result.Initialized != 1 {
		t.Fatalf("relative initializer: %#v, %v", result, err)
	}
}

func TestLegacyVersionTwoShadowedOverridesReuse(t *testing.T) {
	root, planner := externalInitializer(t)
	service := application.Service{Planner: planner}
	req := request(root, client.CopilotCLI)

	if _, err := service.Apply(t.Context(), req); err != nil {
		t.Fatal(err)
	}

	plan, err := planner.Plan(t.Context(), planning.Request{
		RepositoryRoot: root,
		Client:         client.CopilotCLI,
	})
	if err != nil {
		t.Fatal(err)
	}

	inputs := *plan.MCP.Servers[0].Initialization.Inputs
	inputs.Environment = nil
	content, err := json.Marshal(struct {
		Version int                   `json:"version"`
		Inputs  initialization.Inputs `json:"inputs"`
	}{
		Version: 2,
		Inputs:  inputs,
	})
	if err != nil {
		t.Fatal(err)
	}

	attempt := initialization.Attempt{
		FormatVersion: 2,
		ServerID:      "index",
		InputDigest:   fmt.Sprintf("%x", sha256.Sum256(content)),
		Status:        initialization.Succeeded,
	}

	content, err = attempt.Encode()
	if err != nil {
		t.Fatal(err)
	}

	name, _ := initialization.AttemptPath("index")
	write(t, root, name, content)

	manifest := string(read(t, root, "openlune/manifest.yaml"))
	manifest = strings.Replace(manifest, "MODE: server", "MODE: changed-shadowed", 1)
	write(t, root, "openlune/manifest.yaml", []byte(manifest))

	result, err := service.Apply(t.Context(), req)
	if err != nil || result.InitializationReused != 1 || result.Initialized != 0 {
		t.Fatalf("compatible legacy declaration reran: %#v, %v", result, err)
	}

	if got := string(read(t, root, "runs")); got != "run\n" {
		t.Fatalf("legacy initializer repeated effects: %q", got)
	}

	upgraded, err := initialization.DecodeAttempt(read(t, root, name))
	if err != nil || upgraded.FormatVersion != 3 {
		t.Fatalf("legacy attempt not upgraded: %#v, %v", upgraded, err)
	}
}
