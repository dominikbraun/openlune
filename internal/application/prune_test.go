package application_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/verification"
)

func pruning(req application.Request) application.Request {
	req.Prune = true

	return req
}

func exists(t *testing.T, root, name string) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(root, name))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}

	return err == nil
}

func ownedIdentities(t *testing.T, root string) []string {
	t.Helper()
	var ownership struct {
		Records []struct {
			Path string
			Key  string
		}
	}

	if err := json.Unmarshal(read(t, root, planning.OwnershipPath), &ownership); err != nil {
		t.Fatal(err)
	}

	var identities []string

	for _, record := range ownership.Records {
		identities = append(identities, strings.TrimSuffix(record.Path+"#"+record.Key, "#"))
	}

	return identities
}

func launchBindings(t *testing.T, root string) []string {
	t.Helper()
	var launches struct {
		Servers map[string]json.RawMessage `json:"servers"`
	}

	if err := json.Unmarshal(read(t, root, mcp.LaunchPath), &launches); err != nil {
		t.Fatal(err)
	}

	var ids []string

	for id := range launches.Servers {
		ids = append(ids, id)
	}

	return ids
}

func assertConverged(t *testing.T, service application.Service, req application.Request) {
	t.Helper()
	before := fileMetadata(t, req.RepositoryRoot)

	if result, err := service.Apply(ctx, pruning(req)); err != nil || result != (application.Result{}) {
		t.Fatalf("repeated pruning apply did not converge: %#v, %v", result, err)
	}

	assertMetadata(t, before, fileMetadata(t, req.RepositoryRoot))

	verified, err := (verification.Service{Planner: service.Planner}).Verify(ctx, verification.Request{
		RepositoryRoot: req.RepositoryRoot,
		ManifestPath:   req.ManifestPath,
		Client:         req.Client,
	})
	if err != nil || len(verified.Findings) != 0 || len(verified.Environment.RetainedResources) != 0 {
		t.Fatalf("verify after prune: %#v, %v", verified.Findings, err)
	}
}

func TestPruneRemovesUndeclaredFilesAndTheirOwnership(t *testing.T) {
	root := fixture(t)
	planner := planner(t)
	service := application.Service{Planner: planner}
	req := request(root, client.ClaudeCode)

	if _, err := service.Apply(ctx, req); err != nil {
		t.Fatal(err)
	}

	write(t, root, "unrelated.md", []byte("Not OpenLune's.\n"))
	write(t, root, ".claude/agents/local.md", []byte("Not OpenLune's either.\n"))
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  source: instructions.md\n"))

	reviewed, err := planner.Plan(ctx, planning.Request{
		RepositoryRoot: root,
		Client:         client.ClaudeCode,
		Prune:          true,
	})
	if err != nil {
		t.Fatal(err)
	}

	agent := spec.Resource{
		Kind: spec.AgentKind,
		ID:   "reviewer",
	}

	if len(reviewed.Changes) != 1 || reviewed.Changes[0].Action != "remove" || reviewed.Changes[0].After.Exists || reviewed.Changes[0].File.Path != ".claude/agents/reviewer.md" || reviewed.ResourceActions[agent] != "remove" || len(reviewed.Retained) != 0 {
		t.Fatalf("plan did not review the removal: %#v", reviewed)
	}

	// Review alone, and apply without the flag, delete nothing.
	before := fileMetadata(t, root)
	if result, err := service.Apply(ctx, req); err != nil || result != (application.Result{}) {
		t.Fatalf("apply without prune: %#v, %v", result, err)
	}

	assertMetadata(t, before, fileMetadata(t, root))

	verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
		RepositoryRoot: root,
		Client:         client.ClaudeCode,
	})
	if err != nil || len(verified.Findings) != 0 || len(verified.Environment.RetainedResources) != 1 {
		t.Fatalf("verify changed how it treats a retained output: %#v, %v", verified, err)
	}

	result, err := service.Apply(ctx, pruning(req))
	if err != nil || result.Removed != 1 || result.Changed != 0 || !result.OwnershipChanged {
		t.Fatalf("pruning apply: %#v, %v", result, err)
	}

	if exists(t, root, ".claude/agents/reviewer.md") || !exists(t, root, ".claude/agents/local.md") || !exists(t, root, "unrelated.md") || !exists(t, root, "CLAUDE.md") {
		t.Fatal("prune removed the wrong files")
	}

	if identities := ownedIdentities(t, root); !reflect.DeepEqual(identities, []string{"CLAUDE.md"}) {
		t.Fatalf("ownership after prune = %v", identities)
	}

	assertConverged(t, service, req)

	// The file is no longer OpenLune's: declaring it again must not adopt a
	// file a contributor put in its place.
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))

	if result, err := service.Apply(ctx, pruning(req)); err != nil || result.Removed != 1 || exists(t, root, "CLAUDE.md") {
		t.Fatalf("pruning the final declaration: %#v, %v", result, err)
	}

	if identities := ownedIdentities(t, root); len(identities) != 0 {
		t.Fatalf("ownership after pruning everything = %v", identities)
	}

	assertConverged(t, service, req)
}

func TestPruneStopsOnLocalEditBeforeRemovingAnything(t *testing.T) {
	root := fixture(t)
	service := application.Service{Planner: planner(t)}
	req := request(root, client.ClaudeCode)

	if _, err := service.Apply(ctx, req); err != nil {
		t.Fatal(err)
	}

	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))
	write(t, root, ".claude/agents/reviewer.md", []byte("A contributor's own notes.\n"))
	before := fileMetadata(t, root)

	if _, err := service.Apply(ctx, pruning(req)); err == nil || !strings.Contains(err.Error(), ".claude/agents/reviewer.md is missing or locally modified") {
		t.Fatalf("edited output did not stop prune: %v", err)
	}

	// CLAUDE.md is unedited and undeclared, yet must survive the stopped apply.
	assertMetadata(t, before, fileMetadata(t, root))
}

func TestPruneRemovesSkillFilesAndOnlyEmptyDirectories(t *testing.T) {
	requirePOSIXFixture(t, "requires POSIX execute-bit preservation")

	for _, stray := range []string{"", "notes.txt", "scripts/local.sh"} {
		t.Run(stray, func(t *testing.T) {
			root := skillFixture(t)
			service := application.Service{Planner: planner(t)}
			req := request(root, client.ClaudeCode)
			skill := ".claude/skills/review-workflow"

			if _, err := service.Apply(ctx, req); err != nil {
				t.Fatal(err)
			}

			if stray != "" {
				write(t, root, skill+"/"+stray, []byte("Not OpenLune's.\n"))
			}

			write(t, root, ".claude/skills/local/SKILL.md", []byte("A contributor's own skill.\n"))
			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))

			if result, err := service.Apply(ctx, pruning(req)); err != nil || result.Removed != 5 {
				t.Fatalf("pruning apply: %#v, %v", result, err)
			}

			if exists(t, root, skill+"/SKILL.md") || exists(t, root, skill+"/scripts/check.sh") || !exists(t, root, ".claude/skills/local/SKILL.md") {
				t.Fatal("prune removed the wrong skill files")
			}

			if stray == "" && exists(t, root, skill) {
				t.Fatal("the emptied skill directory was kept")
			}

			if stray != "" && !exists(t, root, skill+"/"+stray) {
				t.Fatal("a file OpenLune does not own was removed with its directory")
			}

			if exists(t, root, skill+"/scripts") != (stray == "scripts/local.sh") {
				t.Fatal("subdirectory removal did not follow its contents")
			}

			assertConverged(t, service, req)
		})
	}
}

func TestPruneRemovesMCPEntryAndBindingPreservingUnrelatedSettings(t *testing.T) {
	requirePOSIXFixture(t, "fixture requires /bin/cat")

	const first = "  first:\n    transport: stdio\n    command: /bin/cat\n"
	const second = "  second:\n    transport: stdio\n    command: /bin/cat\n"

	for _, test := range []struct {
		client    client.ID
		path      string
		unrelated string
		keeps     []string
	}{
		{
			client:    client.ClaudeCode,
			path:      ".mcp.json",
			unrelated: `{"mcpServers":{"unrelated":{"command":"keep","unknown":[1,9007199254740993]}},"custom":{"setting":false}}`,
			keeps:     []string{"9007199254740993", `"setting": false`, `"unrelated"`},
		},
		{
			client:    client.Codex,
			path:      ".codex/config.toml",
			unrelated: "# Contributor settings\nmodel = 'custom/model' # keep quotes\nlarge = 9_007_199_254_740_993\n\n[mcp_servers.unrelated]\ncommand = 'keep'\n",
			keeps:     []string{"# Contributor settings\nmodel = 'custom/model' # keep quotes\nlarge = 9_007_199_254_740_993\n", "[mcp_servers.unrelated]\ncommand = 'keep'\n"},
		},
	} {
		t.Run(string(test.client), func(t *testing.T) {
			root, planner := mcpFixture(t, "version: \"0.1\"\nmcp:\n"+first+second)
			write(t, root, test.path, []byte(test.unrelated))
			service := application.Service{Planner: planner}
			req := request(root, test.client)

			if _, err := service.Apply(ctx, req); err != nil {
				t.Fatal(err)
			}

			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\nmcp:\n"+second))

			if result, err := service.Apply(ctx, pruning(req)); err != nil || result.Removed != 0 || result.Changed != 2 {
				t.Fatalf("pruning one server: %#v, %v", result, err)
			}

			native := string(read(t, root, test.path))
			if strings.Contains(native, "first") || !strings.Contains(native, "second") {
				t.Fatalf("native entries after prune: %s", native)
			}

			for _, kept := range test.keeps {
				if !strings.Contains(native, kept) {
					t.Fatalf("prune lost unrelated %q: %s", kept, native)
				}
			}

			if bindings := launchBindings(t, root); !reflect.DeepEqual(bindings, []string{"second"}) {
				t.Fatalf("launch bindings after prune = %v", bindings)
			}

			assertConverged(t, service, req)

			// Removing the last server leaves a document OpenLune never owned
			// and deletes launch settings it owned whole.
			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))

			if result, err := service.Apply(ctx, pruning(req)); err != nil || result.Removed != 1 || result.Changed != 1 {
				t.Fatalf("pruning the last server: %#v, %v", result, err)
			}

			native = string(read(t, root, test.path))
			if strings.Contains(native, "second") || exists(t, root, mcp.LaunchPath) {
				t.Fatalf("last server was not removed: %s", native)
			}

			for _, kept := range test.keeps {
				if !strings.Contains(native, kept) {
					t.Fatalf("prune lost unrelated %q: %s", kept, native)
				}
			}

			if identities := ownedIdentities(t, root); len(identities) != 0 {
				t.Fatalf("ownership after pruning everything = %v", identities)
			}

			assertConverged(t, service, req)
		})
	}
}

func TestPruneStopsOnEditedMCPEntryBeforeRemovingAnything(t *testing.T) {
	requirePOSIXFixture(t, "fixture requires /bin/cat")

	root, planner := mcpFixture(t, "version: \"0.1\"\nmcp:\n  first:\n    transport: stdio\n    command: /bin/cat\n  second:\n    transport: stdio\n    command: /bin/cat\n")
	service := application.Service{Planner: planner}
	req := request(root, client.ClaudeCode)

	if _, err := service.Apply(ctx, req); err != nil {
		t.Fatal(err)
	}

	write(t, root, ".mcp.json", []byte(strings.Replace(string(read(t, root, ".mcp.json")), `"--server"`, `"--edited"`, 1)))
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))
	before := fileMetadata(t, root)

	if _, err := service.Apply(ctx, pruning(req)); err == nil || !strings.Contains(err.Error(), "locally modified") {
		t.Fatalf("edited entry did not stop prune: %v", err)
	}

	assertMetadata(t, before, fileMetadata(t, root))
}

func TestPruneKeepsSharedEntryUntilNoClientClaimsIt(t *testing.T) {
	requirePOSIXFixture(t, "fixture requires /bin/cat")

	const manifest = "version: \"0.1\"\nmcp:\n  echo:\n    transport: stdio\n    command: /bin/cat\n"
	root, planner := mcpFixture(t, manifest)
	service := application.Service{Planner: planner}
	write(t, root, "claude/manifest.yaml", []byte(manifest))
	copilot := request(root, client.Copilot)
	claude := request(root, client.ClaudeCode)
	claude.ManifestPath = "claude/manifest.yaml"

	for _, req := range []application.Request{copilot, claude} {
		if _, err := service.Apply(ctx, req); err != nil {
			t.Fatal(err)
		}
	}

	shared := read(t, root, ".mcp.json")
	launches := read(t, root, mcp.LaunchPath)
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))

	reviewed, err := planner.Plan(ctx, planning.Request{
		RepositoryRoot: root,
		Client:         client.Copilot,
		Prune:          true,
	})
	if err != nil {
		t.Fatal(err)
	}

	kept := 0

	for _, removed := range reviewed.Removed {
		if removed.Path == ".mcp.json" || removed.Path == mcp.LaunchPath {
			kept++

			if !reflect.DeepEqual(removed.KeptFor, []client.ID{client.ClaudeCode}) {
				t.Fatalf("shared output was not kept for Claude Code: %#v", removed)
			}
		}
	}

	if kept != 2 {
		t.Fatalf("review did not name both shared outputs: %#v", reviewed.Removed)
	}

	// Copilot's private entry goes; the entry and binding Claude Code still
	// declares stay byte-identical.
	if result, err := service.Apply(ctx, pruning(copilot)); err != nil || result.Removed != 0 || result.Changed != 1 {
		t.Fatalf("pruning one of two clients: %#v, %v", result, err)
	}

	if string(read(t, root, ".mcp.json")) != string(shared) || string(read(t, root, mcp.LaunchPath)) != string(launches) || strings.Contains(string(read(t, root, ".github/mcp.json")), "echo") {
		t.Fatal("prune changed an output another client still declares, or kept a private one")
	}

	assertConverged(t, service, copilot)

	if result, err := service.Apply(ctx, claude); err != nil || result != (application.Result{}) {
		t.Fatalf("remaining client no longer converges: %#v, %v", result, err)
	}

	write(t, root, "claude/manifest.yaml", []byte("version: \"0.1\"\n"))

	if result, err := service.Apply(ctx, pruning(claude)); err != nil || result.Removed != 1 || result.Changed != 1 {
		t.Fatalf("pruning the last client: %#v, %v", result, err)
	}

	if strings.Contains(string(read(t, root, ".mcp.json")), "echo") || exists(t, root, mcp.LaunchPath) {
		t.Fatal("entry or launch binding survived its last declaration")
	}

	assertConverged(t, service, claude)
}

func TestFailedPruningApplyRestoresRemovedFiles(t *testing.T) {
	requirePOSIXFixture(t, "requires a read-only directory to fail a write")

	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}

	const server = "mcp:\n  docs:\n    transport: http\n    url: https://mcp.example.invalid/mcp\n"
	root := fixture(t)
	manifest := string(read(t, root, "openlune/manifest.yaml"))
	write(t, root, "openlune/manifest.yaml", []byte(manifest+server))
	service := application.Service{Planner: planner(t)}
	req := request(root, client.ClaudeCode)

	if _, err := service.Apply(ctx, req); err != nil {
		t.Fatal(err)
	}

	agent := read(t, root, ".claude/agents/reviewer.md")
	ownership := read(t, root, planning.OwnershipPath)
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  source: instructions.md\n"))

	// The agent file is removed first. Rewriting .mcp.json then fails, because
	// its directory accepts no new files.
	if err := os.Chmod(root, 0500); err != nil {
		t.Fatal(err)
	}

	_, err := service.Apply(ctx, pruning(req))

	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}

	if err == nil || !strings.Contains(err.Error(), "rollback restored or removed 1 of 1") {
		t.Fatalf("failed pruning apply not reported: %v", err)
	}

	if string(read(t, root, ".claude/agents/reviewer.md")) != string(agent) || string(read(t, root, planning.OwnershipPath)) != string(ownership) || !strings.Contains(string(read(t, root, ".mcp.json")), "docs") {
		t.Fatal("failed pruning apply left a removal or its ownership in place")
	}

	if result, err := service.Apply(ctx, pruning(req)); err != nil || result.Removed != 1 || result.Changed != 1 {
		t.Fatalf("pruning apply after rollback: %#v, %v", result, err)
	}

	assertConverged(t, service, req)
}
