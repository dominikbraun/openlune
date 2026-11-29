package application_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/verification"
)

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

	if result, err := service.Apply(ctx, req); err != nil || result != (application.Result{}) {
		t.Fatalf("repeated apply did not converge: %#v, %v", result, err)
	}

	assertMetadata(t, before, fileMetadata(t, req.RepositoryRoot))

	verified, err := (verification.Service{Planner: service.Planner}).Verify(ctx, verification.Request{
		RepositoryRoot: req.RepositoryRoot,
		ManifestPath:   req.ManifestPath,
		Client:         req.Client,
	})
	if err != nil || len(verified.Findings) != 0 {
		t.Fatalf("verify after removal: %#v, %v", verified.Findings, err)
	}
}

func TestApplyRemovesUndeclaredFilesAndTheirOwnership(t *testing.T) {
	root := fixture(t)
	planner := planner(t)
	service := application.Service{Planner: planner}
	req := request(root, client.ClaudeCode)

	if _, err := service.Apply(ctx, req); err != nil {
		t.Fatal(err)
	}

	write(t, root, "unrelated.md", []byte("Not OpenLune's.\n"))
	write(t, root, ".claude/agents/local.md", []byte("Not OpenLune's either.\n"))
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\n"))

	reviewed, err := planner.Plan(ctx, planning.Request{
		RepositoryRoot: root,
		Client:         client.ClaudeCode,
	})
	if err != nil {
		t.Fatal(err)
	}

	agent := spec.Resource{
		Kind: spec.AgentKind,
		ID:   "reviewer",
	}

	if len(reviewed.Changes) != 1 || reviewed.Changes[0].Action != "remove" || reviewed.Changes[0].After.Exists || reviewed.Changes[0].File.Path != ".claude/agents/reviewer.md" || reviewed.ResourceActions[agent] != "remove" {
		t.Fatalf("plan did not review the removal: %#v", reviewed)
	}

	// Review alone deletes nothing, and verify reports the pending removal.
	verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
		RepositoryRoot: root,
		Client:         client.ClaudeCode,
	})
	if err != nil || len(verified.Findings) != 1 || verified.Findings[0].Path != ".claude/agents/reviewer.md" || verified.Findings[0].Message != "no longer declared" || !exists(t, root, ".claude/agents/reviewer.md") {
		t.Fatalf("verify before the removal is applied: %#v, %v", verified.Findings, err)
	}

	result, err := service.Apply(ctx, req)
	if err != nil || result.Removed != 1 || result.Changed != 0 || !result.OwnershipChanged {
		t.Fatalf("removing apply: %#v, %v", result, err)
	}

	if exists(t, root, ".claude/agents/reviewer.md") || !exists(t, root, ".claude/agents/local.md") || !exists(t, root, "unrelated.md") || !exists(t, root, "CLAUDE.md") {
		t.Fatal("apply removed the wrong files")
	}

	if identities := ownedIdentities(t, root); !reflect.DeepEqual(identities, []string{"CLAUDE.md"}) {
		t.Fatalf("ownership after removal = %v", identities)
	}

	assertConverged(t, service, req)

	// The file is no longer OpenLune's: declaring it again must not adopt a
	// file a contributor put in its place.
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))

	if result, err := service.Apply(ctx, req); err != nil || result.Removed != 1 || exists(t, root, "CLAUDE.md") {
		t.Fatalf("removing the final declaration: %#v, %v", result, err)
	}

	if identities := ownedIdentities(t, root); len(identities) != 0 {
		t.Fatalf("ownership after removing everything = %v", identities)
	}

	assertConverged(t, service, req)
}

func TestRemovalStopsOnLocalEditBeforeRemovingAnything(t *testing.T) {
	root := fixture(t)
	service := application.Service{Planner: planner(t)}
	req := request(root, client.ClaudeCode)

	if _, err := service.Apply(ctx, req); err != nil {
		t.Fatal(err)
	}

	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))
	write(t, root, ".claude/agents/reviewer.md", []byte("A contributor's own notes.\n"))
	before := fileMetadata(t, root)

	if _, err := service.Apply(ctx, req); err == nil || !strings.Contains(err.Error(), ".claude/agents/reviewer.md was changed") {
		t.Fatalf("edited output did not stop removal: %v", err)
	}

	// CLAUDE.md is unedited and undeclared, yet must survive the stopped apply.
	assertMetadata(t, before, fileMetadata(t, root))
}

func TestApplyRemovesSkillFilesAndOnlyEmptyDirectories(t *testing.T) {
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

			if result, err := service.Apply(ctx, req); err != nil || result.Removed != 5 {
				t.Fatalf("removing apply: %#v, %v", result, err)
			}

			if exists(t, root, skill+"/SKILL.md") || exists(t, root, skill+"/scripts/check.sh") || !exists(t, root, ".claude/skills/local/SKILL.md") {
				t.Fatal("apply removed the wrong skill files")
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

func TestApplyRemovesMCPEntryAndBindingPreservingUnrelatedSettings(t *testing.T) {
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

			if result, err := service.Apply(ctx, req); err != nil || result.Removed != 0 || result.Changed != 2 {
				t.Fatalf("removing one server: %#v, %v", result, err)
			}

			native := string(read(t, root, test.path))
			if strings.Contains(native, "first") || !strings.Contains(native, "second") {
				t.Fatalf("native entries after removal: %s", native)
			}

			for _, kept := range test.keeps {
				if !strings.Contains(native, kept) {
					t.Fatalf("removal lost unrelated %q: %s", kept, native)
				}
			}

			if bindings := launchBindings(t, root); !reflect.DeepEqual(bindings, []string{"second"}) {
				t.Fatalf("launch bindings after removal = %v", bindings)
			}

			assertConverged(t, service, req)

			// Removing the last server leaves a document OpenLune never owned
			// and deletes launch settings it owned whole.
			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))

			if result, err := service.Apply(ctx, req); err != nil || result.Removed != 1 || result.Changed != 1 {
				t.Fatalf("removing the last server: %#v, %v", result, err)
			}

			native = string(read(t, root, test.path))
			if strings.Contains(native, "second") || exists(t, root, mcp.LaunchPath) {
				t.Fatalf("last server was not removed: %s", native)
			}

			for _, kept := range test.keeps {
				if !strings.Contains(native, kept) {
					t.Fatalf("removal lost unrelated %q: %s", kept, native)
				}
			}

			if identities := ownedIdentities(t, root); len(identities) != 0 {
				t.Fatalf("ownership after removing everything = %v", identities)
			}

			assertConverged(t, service, req)
		})
	}
}

func TestRemovalStopsOnEditedMCPEntryBeforeRemovingAnything(t *testing.T) {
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

	if _, err := service.Apply(ctx, req); err == nil || !strings.Contains(err.Error(), "changed after OpenLune wrote it") {
		t.Fatalf("edited entry did not stop removal: %v", err)
	}

	assertMetadata(t, before, fileMetadata(t, root))
}

func TestRemovalKeepsSharedEntryUntilNoClientClaimsIt(t *testing.T) {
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

	// Verify names the kept outputs, not only the ownership record.
	verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
		RepositoryRoot: root,
		Client:         client.Copilot,
	})
	if err != nil {
		t.Fatal(err)
	}

	named := 0

	for _, finding := range verified.Findings {
		if finding.Path == planning.OwnershipPath {
			t.Fatalf("pending release reported as unrecorded setup: %#v", verified.Findings)
		}

		if (strings.HasPrefix(finding.Path, ".mcp.json (") || finding.Path == mcp.LaunchPath) && finding.Message == "no longer declared" {
			named++
		}
	}

	if named != 2 {
		t.Fatalf("verify did not name the shared outputs: %#v", verified.Findings)
	}

	// Copilot's private entry goes; the entry and binding Claude Code still
	// declares stay byte-identical.
	if result, err := service.Apply(ctx, copilot); err != nil || result.Removed != 0 || result.Changed != 1 {
		t.Fatalf("removing one of two clients: %#v, %v", result, err)
	}

	if string(read(t, root, ".mcp.json")) != string(shared) || string(read(t, root, mcp.LaunchPath)) != string(launches) || strings.Contains(string(read(t, root, ".github/mcp.json")), "echo") {
		t.Fatal("removal changed an output another client still declares, or kept a private one")
	}

	assertConverged(t, service, copilot)

	if result, err := service.Apply(ctx, claude); err != nil || result != (application.Result{}) {
		t.Fatalf("remaining client no longer converges: %#v, %v", result, err)
	}

	write(t, root, "claude/manifest.yaml", []byte("version: \"0.1\"\n"))

	if result, err := service.Apply(ctx, claude); err != nil || result.Removed != 1 || result.Changed != 1 {
		t.Fatalf("removing the last client: %#v, %v", result, err)
	}

	if strings.Contains(string(read(t, root, ".mcp.json")), "echo") || exists(t, root, mcp.LaunchPath) {
		t.Fatal("entry or launch binding survived its last declaration")
	}

	assertConverged(t, service, claude)
}

func TestFailedApplyRestoresRemovedFiles(t *testing.T) {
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
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\n"))

	// The agent file is removed first. Rewriting .mcp.json then fails, because
	// its directory accepts no new files.
	if err := os.Chmod(root, 0500); err != nil {
		t.Fatal(err)
	}

	_, err := service.Apply(ctx, req)

	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}

	if err == nil || !strings.Contains(err.Error(), "rollback restored or removed 1 of 1") {
		t.Fatalf("failed apply not reported: %v", err)
	}

	if string(read(t, root, ".claude/agents/reviewer.md")) != string(agent) || string(read(t, root, planning.OwnershipPath)) != string(ownership) || !strings.Contains(string(read(t, root, ".mcp.json")), "docs") {
		t.Fatal("failed apply left a removal or its ownership in place")
	}

	if result, err := service.Apply(ctx, req); err != nil || result.Removed != 1 || result.Changed != 1 {
		t.Fatalf("apply after rollback: %#v, %v", result, err)
	}

	assertConverged(t, service, req)
}

func TestRemovingLastStdioServerLeavesOtherClientsLaunchSettings(t *testing.T) {
	requirePOSIXFixture(t, "fixture requires /bin/cat")

	root, planner := mcpFixture(t, "version: \"0.1\"\nmcp:\n  first:\n    name: copilot-first\n    transport: stdio\n    command: /bin/cat\n")
	service := application.Service{Planner: planner}
	copilot := request(root, client.Copilot)

	write(t, root, "claude/manifest.yaml", []byte("version: \"0.1\"\nmcp:\n  second:\n    transport: stdio\n    command: /bin/cat\n"))
	claude := request(root, client.ClaudeCode)
	claude.ManifestPath = "claude/manifest.yaml"

	for _, req := range []application.Request{copilot, claude} {
		if _, err := service.Apply(ctx, req); err != nil {
			t.Fatal(err)
		}
	}

	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))

	// The launch settings are rewritten, so the review must not call them kept.
	reviewed := plan(t, planner, root, client.Copilot)
	if slices.ContainsFunc(reviewed.Removed, func(removed planning.RemovedOutput) bool { return removed.Path == mcp.LaunchPath }) || !slices.ContainsFunc(reviewed.Changes, func(change planning.Change) bool {
		return change.File.Path == mcp.LaunchPath && change.Action == "update"
	}) {
		t.Fatalf("rewritten launch settings reviewed as kept: %#v", reviewed.Removed)
	}

	if _, err := service.Apply(ctx, copilot); err != nil {
		t.Fatal(err)
	}

	if bindings := launchBindings(t, root); !reflect.DeepEqual(bindings, []string{"second"}) {
		t.Fatalf("launch bindings after one client removed its server = %v", bindings)
	}

	assertConverged(t, service, copilot)
	assertConverged(t, service, claude)

	write(t, root, "claude/manifest.yaml", []byte("version: \"0.1\"\n"))

	if _, err := service.Apply(ctx, claude); err != nil || exists(t, root, mcp.LaunchPath) {
		t.Fatal("launch settings survived their last client", err)
	}

	assertConverged(t, service, claude)
}

// An interrupted apply, or a contributor, may remove an output before its
// ownership is released. A declared one is created again; an undeclared one
// only releases its claim.
func TestUndeclaredOutputsAlreadyGoneReleaseTheirOwnership(t *testing.T) {
	requirePOSIXFixture(t, "fixture requires /bin/cat")

	root, planner := mcpFixture(t, "version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\nagents:\n  reviewer:\n    description: Reviews changes.\n    instructions: reviewer.md\nmcp:\n  first:\n    transport: stdio\n    command: /bin/cat\n  second:\n    transport: stdio\n    command: /bin/cat\n")
	write(t, root, "openlune/instructions.md", []byte("Guidance.\n"))
	write(t, root, "openlune/reviewer.md", []byte("Review.\n"))
	service := application.Service{Planner: planner}
	req := request(root, client.ClaudeCode)

	if _, err := service.Apply(ctx, req); err != nil {
		t.Fatal(err)
	}

	var native map[string]map[string]json.RawMessage
	if err := json.Unmarshal(read(t, root, ".mcp.json"), &native); err != nil {
		t.Fatal(err)
	}

	delete(native["mcpServers"], "first")
	edited, err := json.Marshal(native)
	if err != nil {
		t.Fatal(err)
	}

	write(t, root, ".mcp.json", edited)

	if err := os.Remove(filepath.Join(root, ".claude/agents/reviewer.md")); err != nil {
		t.Fatal(err)
	}

	// Still declared, the missing outputs are planned as creates.
	agent := spec.Resource{
		Kind: spec.AgentKind,
		ID:   "reviewer",
	}
	server := spec.Resource{
		Kind: spec.MCPKind,
		ID:   "first",
	}
	result, err := service.Planner.Plan(ctx, planning.Request{
		RepositoryRoot: root,
		Client:         client.ClaudeCode,
	})
	if err != nil || result.ResourceActions[agent] != "create" || result.ResourceActions[server] != "create" {
		t.Fatalf("missing declared outputs were not created again: %v, %v", result.ResourceActions, err)
	}

	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\nmcp:\n  second:\n    transport: stdio\n    command: /bin/cat\n"))

	if result, err := service.Apply(ctx, req); err != nil || result.Removed != 0 || !result.OwnershipChanged {
		t.Fatalf("apply after outputs were removed by hand: %#v, %v", result, err)
	}

	if identities := ownedIdentities(t, root); !reflect.DeepEqual(identities, []string{".mcp.json#second", ".openlune/mcp.json", "CLAUDE.md"}) {
		t.Fatalf("ownership after releasing missing outputs = %v", identities)
	}

	if bindings := launchBindings(t, root); !reflect.DeepEqual(bindings, []string{"second"}) {
		t.Fatalf("launch bindings = %v", bindings)
	}

	assertConverged(t, service, req)
}

func TestRemovedSkillDirectoryIsFoundWhenASubdirectoryRepeatsItsID(t *testing.T) {
	requirePOSIXFixture(t, "requires POSIX execute-bit preservation")

	// The skill is named like its own subdirectory and like the shared parent.
	for _, id := range []string{"scripts", "skills"} {
		t.Run(id, func(t *testing.T) {
			root := skillFixture(t)
			service := application.Service{Planner: planner(t)}
			req := request(root, client.ClaudeCode)

			if id != "scripts" {
				if err := os.Rename(filepath.Join(root, "openlune/skills/review/scripts"), filepath.Join(root, "openlune/skills/review", id)); err != nil {
					t.Fatal(err)
				}
			}

			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\nskills:\n  "+id+":\n    source: skills/review\n"))

			if _, err := service.Apply(ctx, req); err != nil || !exists(t, root, ".claude/skills/"+id+"/"+id+"/check.sh") {
				t.Fatal("skill was not published", err)
			}

			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))

			if _, err := service.Apply(ctx, req); err != nil {
				t.Fatal(err)
			}

			if exists(t, root, ".claude/skills/"+id) || !exists(t, root, ".claude/skills") {
				t.Fatal("cleanup stopped below the skill directory or went above it")
			}
		})
	}
}
