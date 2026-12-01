package application_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/verification"
)

// committedFixture lists clients in the instructions-and-agents manifest.
// Codex cannot restrict the reviewer's tools, which is a deviation.
func committedFixture(t *testing.T, listed string, extra string) string {
	t.Helper()
	root := fixture(t)
	content := append(read(t, root, "openlune/manifest.yaml"), []byte("commit: "+listed+"\n"+extra)...)
	write(t, root, "openlune/manifest.yaml", content)

	return root
}

func verifyFindings(t *testing.T, service planning.Service, root string, id client.ID) []verification.Finding {
	t.Helper()
	verified, err := (verification.Service{Planner: service}).Verify(ctx, verification.Request{
		RepositoryRoot: root,
		Client:         id,
	})
	if err != nil {
		t.Fatal(err)
	}

	return verified.Findings
}

func TestCommittedClientsApplyInOneReviewedRun(t *testing.T) {
	root := committedFixture(t, "[claude-code, codex]", "")
	service := planner(t)
	applier := application.Service{Planner: service}
	var reviews []planning.Result
	apply := application.Request{
		RepositoryRoot: root,
		Confirm: func(_ context.Context, result planning.Result) (bool, error) {
			reviews = append(reviews, result)

			return true, nil
		},
	}

	result, err := applier.Apply(ctx, apply)
	if err != nil {
		t.Fatal(err)
	}

	if len(reviews) != 1 || len(reviews[0].Clients) != 2 || reviews[0].Clients[0].Client != client.ClaudeCode || reviews[0].Clients[1].Client != client.Codex {
		t.Fatalf("reviews = %#v", reviews)
	}

	// Writing the deviating client's outputs needs its deviation accepted.
	if deviations := reviews[0].UnacceptedDeviations; len(deviations) != 1 || deviations[0].Resource.ID != "reviewer" {
		t.Fatalf("unaccepted deviations = %#v", deviations)
	}

	// AGENTS.md is Codex's alone here; CLAUDE.md is Claude Code's.
	for _, name := range []string{"CLAUDE.md", "AGENTS.md", ".claude/agents/reviewer.md", ".codex/agents/reviewer.toml"} {
		read(t, root, name)
	}

	if result.Changed != 4 || !result.OwnershipChanged {
		t.Fatalf("apply result = %#v", result)
	}

	if findings := verifyFindings(t, service, root, ""); len(findings) != 0 {
		t.Fatalf("verify after apply: %#v", findings)
	}

	again := plan(t, service, root, "")
	if len(again.Changes) != 0 || again.OwnershipChanged || len(again.UnacceptedDeviations) != 0 {
		t.Fatalf("converged run: %#v", again)
	}

	// A listed client chosen for the checkout changes nothing.
	if listed := plan(t, service, root, client.Codex); !reflect.DeepEqual(listed, again) {
		t.Fatal("choosing a listed client changed the run")
	}
}

func TestFreshCloneOfCommittedOutputsHasNothingToApply(t *testing.T) {
	source := committedFixture(t, "[claude-code, codex]", "")
	service := planner(t)
	applier := application.Service{Planner: service}
	if _, err := applier.Apply(ctx, request(source, "")); err != nil {
		t.Fatal(err)
	}

	// A clone has the committed tree but no local records.
	clone := t.TempDir()
	if err := os.CopyFS(clone, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(filepath.Join(clone, ".openlune")); err != nil {
		t.Fatal(err)
	}

	fresh := plan(t, service, clone, "")
	if len(fresh.Changes) != 0 || len(fresh.UnacceptedDeviations) != 0 || !fresh.OwnershipChanged || !fresh.RecordOnly || len(fresh.Clients[1].Replaced) != 0 {
		t.Fatalf("fresh clone plan: %#v", fresh)
	}

	if findings := verifyFindings(t, service, clone, ""); len(findings) != 0 {
		t.Fatalf("fresh clone verify: %#v", findings)
	}

	// The rendering, not a record, decides a listed output: an edit in a
	// clone that never applied is a finding as an unapplied change is.
	edited := t.TempDir()
	if err := os.CopyFS(edited, os.DirFS(clone)); err != nil {
		t.Fatal(err)
	}

	write(t, edited, "CLAUDE.md", []byte("edited by hand\n"))
	want := []verification.Finding{{
		Client: client.ClaudeCode,
		Resource: spec.Resource{
			Kind: spec.InstructionsKind,
			ID:   "project",
		},
		Path:    "CLAUDE.md",
		Message: "differs from the manifest",
	}}
	if findings := verifyFindings(t, service, edited, ""); !reflect.DeepEqual(findings, want) {
		t.Fatalf("verify of an edited clone: %#v", findings)
	}

	// Apply records the outputs it found, so a later removal can find them.
	recorded, err := applier.Apply(ctx, request(clone, ""))
	if err != nil || recorded.Changed != 0 || !recorded.OwnershipChanged {
		t.Fatalf("record outputs: %#v, %v", recorded, err)
	}

	write(t, clone, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\ncommit: [claude-code, codex]\n"))
	removal := plan(t, service, clone, "")
	var removed []string

	for _, change := range removal.Changes {
		if change.Action == "remove" {
			removed = append(removed, change.File.Path)
		}
	}

	slices.Sort(removed)

	if !reflect.DeepEqual(removed, []string{".claude/agents/reviewer.md", ".codex/agents/reviewer.toml"}) {
		t.Fatalf("removals = %v", removed)
	}
}

func TestListedOutputsFollowTheRenderingNotTheRecord(t *testing.T) {
	root := committedFixture(t, "[claude-code]", "mcp:\n  docs:\n    transport: http\n    url: https://docs.example.invalid/mcp\n")
	service := planner(t)
	applier := application.Service{Planner: service}
	rendered := plan(t, service, root, "")
	var claude []byte

	for _, change := range rendered.Changes {
		if change.File.Path == "CLAUDE.md" {
			claude = change.After.Content
		}
	}

	// Hand-written content and an unrelated entry already exist.
	write(t, root, "CLAUDE.md", []byte("hand-written\n"))
	write(t, root, ".mcp.json", []byte(`{"mcpServers":{"docs":{"type":"stdio","command":"old"},"other":{"command":"keep"}}}`))
	replacing := plan(t, service, root, "")
	project := spec.Resource{
		Kind: spec.InstructionsKind,
		ID:   "project",
	}
	docs := spec.Resource{
		Kind: spec.MCPKind,
		ID:   "docs",
	}
	want := []planning.ReplacedOutput{
		{
			Resource: project,
			Path:     "CLAUDE.md",
		},
		{
			Resource:   docs,
			Path:       ".mcp.json",
			NativeName: "docs",
		},
	}

	if !reflect.DeepEqual(replacing.Replaced, want) || replacing.ResourceActions[project] != "update" || replacing.ResourceActions[docs] != "update" {
		t.Fatalf("replacing plan: %#v, actions %#v", replacing.Replaced, replacing.ResourceActions)
	}

	if _, err := applier.Apply(ctx, request(root, "")); err != nil {
		t.Fatal(err)
	}

	var document struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(read(t, root, ".mcp.json"), &document); err != nil {
		t.Fatal(err)
	}

	if document.MCPServers["other"]["command"] != "keep" || document.MCPServers["docs"]["url"] != "https://docs.example.invalid/mcp" || string(read(t, root, "CLAUDE.md")) != string(claude) {
		t.Fatalf("applied outputs: %#v", document)
	}

	// A recorded output this checkout wrote is replaced without the warning.
	write(t, root, "openlune/instructions.md", []byte("Updated guidance.\n"))
	updated := plan(t, service, root, "")
	if len(updated.Changes) != 1 || updated.Changes[0].File.Path != "CLAUDE.md" || len(updated.Replaced) != 0 {
		t.Fatalf("recorded update: %#v", updated)
	}

	// A pulled output that equals the rendering is up to date though the
	// record still names the old bytes.
	write(t, root, "CLAUDE.md", updated.Changes[0].After.Content)
	pulled := plan(t, service, root, "")
	if len(pulled.Changes) != 0 || !pulled.RecordOnly {
		t.Fatalf("pulled output: %#v", pulled)
	}

	// Local edits and deletions are reviewed changes, not refusals.
	write(t, root, "CLAUDE.md", []byte("local edit\n"))
	if edited := plan(t, service, root, ""); len(edited.Changes) != 1 || len(edited.Replaced) != 1 {
		t.Fatalf("edited output: %#v", edited)
	}

	if err := os.Remove(filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}

	if deleted := plan(t, service, root, ""); len(deleted.Changes) != 1 || deleted.Changes[0].Action != "create" || len(deleted.Replaced) != 0 {
		t.Fatalf("deleted output: %#v", deleted)
	}
}

func TestPersonalClientKeepsTodaysOwnershipRules(t *testing.T) {
	root := committedFixture(t, "[claude-code]", "")
	service := planner(t)

	// Grok Build reads the AGENTS.md Codex would also write; it is Grok Build's alone.
	write(t, root, "AGENTS.md", []byte("hand-written\n"))
	if _, err := service.Plan(ctx, planning.Request{
		RepositoryRoot: root,
		Client:         client.GrokBuild,
	}); err == nil || !strings.Contains(err.Error(), "client grok-build: AGENTS.md already exists and OpenLune did not write it") {
		t.Fatalf("personal client replaced an unrecorded file: %v", err)
	}

	if err := os.Remove(filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}

	result, err := (application.Service{Planner: service}).Apply(ctx, request(root, client.GrokBuild))
	if err != nil {
		t.Fatal(err)
	}

	if result.Changed != 4 {
		t.Fatalf("listed and personal outputs: %#v", result)
	}

	write(t, root, "AGENTS.md", []byte("local edit\n"))
	if _, err := service.Plan(ctx, planning.Request{
		RepositoryRoot: root,
		Client:         client.GrokBuild,
	}); err == nil || !strings.Contains(err.Error(), "changed after OpenLune wrote it") {
		t.Fatalf("personal client's edited output: %v", err)
	}
}

func TestSharedOutputsThatListedClientsRenderDifferently(t *testing.T) {
	restricted := "mcp:\n  docs:\n    transport: http\n    url: https://docs.example.invalid/mcp\n    tools: [search]\n"
	service := planner(t)

	// Copilot and Claude Code share .mcp.json but not a tool restriction.
	both := committedFixture(t, "[claude-code, copilot]", restricted)
	if _, err := (application.Service{Planner: service}).Apply(ctx, request(both, "")); err == nil || !strings.Contains(err.Error(), "commit lists claude-code and copilot, which render .mcp.json#/mcpServers/docs differently for mcp docs") {
		t.Fatalf("listed pair conflict: %v", err)
	}

	// A personal client is refused for the resource, as a second client is.
	one := committedFixture(t, "[claude-code]", restricted)
	if _, err := service.Plan(ctx, planning.Request{
		RepositoryRoot: one,
		Client:         client.Copilot,
	}); err == nil || !strings.Contains(err.Error(), "client copilot: shared output conflict at .mcp.json#/mcpServers/docs") {
		t.Fatalf("personal client conflict: %v", err)
	}
}

// A server the run removes is released by every listed client in the same
// apply.
func TestRunRemovesAServerForEveryListedClient(t *testing.T) {
	command, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	instructions := "version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\ncommit: [claude-code, grok-build]\n"
	root, service := mcpFixture(t, instructions+"mcp:\n  probe:\n    transport: stdio\n    command: '"+command+"'\n")
	write(t, root, "openlune/instructions.md", []byte("Guidance.\n"))
	applier := application.Service{Planner: service}

	if _, err := applier.Apply(ctx, request(root, "")); err != nil {
		t.Fatal(err)
	}

	write(t, root, "openlune/manifest.yaml", []byte(instructions))
	removal := plan(t, service, root, "")
	var removed []string

	for _, setup := range removal.Clients {
		for _, output := range setup.Removed {
			removed = append(removed, string(setup.Client)+" "+output.Path)
		}
	}

	if !reflect.DeepEqual(removed, []string{"claude-code .mcp.json", "grok-build .cursor/mcp.json"}) {
		t.Fatalf("removed = %v", removed)
	}

	if _, err := applier.Apply(ctx, request(root, "")); err != nil {
		t.Fatal(err)
	}

	if findings := verifyFindings(t, service, root, ""); len(findings) != 0 {
		t.Fatalf("verify after removal: %#v", findings)
	}
}

const skillManifest = "version: \"0.1\"\nskills:\n  repository-notes:\n    source: skills/repository-notes\n"

// Codex and Antigravity read the same skill files, which one apply writes
// once for both and a removal deletes once.
func TestListedClientsShareWholeFiles(t *testing.T) {
	root := fixture(t)
	write(t, root, "openlune/manifest.yaml", []byte(skillManifest+"commit: [codex, antigravity]\n"))
	service := planner(t)
	applier := application.Service{Planner: service}

	if _, err := applier.Apply(ctx, request(root, "")); err != nil {
		t.Fatal(err)
	}

	// The later client sees the file the earlier one writes in the same run,
	// so an update of a recorded file replaces nothing unknown.
	write(t, root, "openlune/skills/repository-notes/SKILL.md", append(read(t, root, "openlune/skills/repository-notes/SKILL.md"), "Updated.\n"...))
	updated := plan(t, service, root, "")
	if len(updated.Changes) != 1 || updated.Changes[0].Action != "update" || len(updated.Clients[0].Replaced)+len(updated.Clients[1].Replaced) != 0 {
		t.Fatalf("shared update: %#v", updated)
	}

	if _, err := applier.Apply(ctx, request(root, "")); err != nil {
		t.Fatal(err)
	}

	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ncommit: [codex, antigravity]\n"))
	removal := plan(t, service, root, "")

	// The output is removed in this run, not kept for Antigravity.
	if kept := removal.Clients[0].Removed; len(kept) != 0 {
		t.Fatalf("codex keeps outputs the run removes: %#v", kept)
	}

	var removed []string

	for _, change := range removal.Changes {
		if change.Action == "remove" {
			removed = append(removed, change.File.Path)
		}
	}

	if len(removed) != 3 || len(removal.Clients[1].Removed) != 3 {
		t.Fatalf("removal: %v, %#v", removed, removal.Clients[1].Removed)
	}

	if findings := verifyFindings(t, service, root, ""); len(findings) != 3 || slices.ContainsFunc(findings, func(finding verification.Finding) bool { return finding.Client != client.Antigravity }) {
		t.Fatalf("verify reports each removal once: %#v", findings)
	}

	if _, err := applier.Apply(ctx, request(root, "")); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(root, ".agents/skills/repository-notes")); !os.IsNotExist(err) {
		t.Fatal("shared skill outlived its removal", err)
	}
}

// Releasing a claim is reviewed work for a listed client, as for any other.
func TestListedClientReleasingAClaimNeedsReview(t *testing.T) {
	root := fixture(t)
	write(t, root, "openlune/manifest.yaml", []byte(skillManifest+"commit: [antigravity]\n"))
	service := planner(t)

	if _, err := (application.Service{Planner: service}).Apply(ctx, request(root, client.Codex)); err != nil {
		t.Fatal(err)
	}

	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ncommit: [antigravity]\n"))
	release := plan(t, service, root, "")

	if len(release.Changes) != 0 || len(release.Removed) != 3 || !release.OwnershipChanged || release.RecordOnly {
		t.Fatalf("release: %#v", release)
	}

	if findings := verifyFindings(t, service, root, ""); len(findings) != 3 {
		t.Fatalf("verify of the release: %#v", findings)
	}
}

// A personal client's record needs approval though the listed clients' only
// records what is in place.
func TestPersonalClientsRecordNeedsApproval(t *testing.T) {
	root := fixture(t)
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ncommit: [claude-code]\n"))
	run := plan(t, planner(t), root, client.Codex)

	if len(run.Changes) != 0 || !run.Clients[0].RecordOnly || !run.OwnershipChanged || run.RecordOnly {
		t.Fatalf("run: %#v", run)
	}
}

// A checkout that already applied pulls commits that changed the listed
// outputs. Recording what the pull left needs no review: the deviations the
// committer dealt with, and generated files already gone.
func TestRecordedCheckoutFollowsAPull(t *testing.T) {
	root := committedFixture(t, "[codex]", "")
	restricting := read(t, root, "openlune/manifest.yaml")
	unrestricted := bytes.Replace(restricting, []byte("    capabilities: [files.read, files.find, files.search]\n"), nil, 1)
	write(t, root, "openlune/manifest.yaml", unrestricted)
	service := planner(t)
	applier := application.Service{Planner: service}

	if _, err := applier.Apply(ctx, request(root, "")); err != nil {
		t.Fatal(err)
	}

	settled := func(pull string) {
		t.Helper()
		result := plan(t, service, root, "")

		if len(result.Changes) != 0 || len(result.UnacceptedDeviations) != 0 || !result.OwnershipChanged || !result.RecordOnly {
			t.Fatalf("%s: %d changes, unaccepted %v, ownership changed %t, record only %t", pull, len(result.Changes), result.UnacceptedDeviations, result.OwnershipChanged, result.RecordOnly)
		}

		if findings := verifyFindings(t, service, root, ""); len(findings) != 0 {
			t.Fatalf("%s: verify %#v", pull, findings)
		}

		if _, err := applier.Apply(ctx, request(root, "")); err != nil {
			t.Fatal(err)
		}
	}

	// Codex cannot restrict tools, so its committed outputs stay as they are.
	write(t, root, "openlune/manifest.yaml", restricting)
	settled("pull that adds a deviation")

	write(t, root, "openlune/manifest.yaml", unrestricted)
	settled("pull that removes a deviation")

	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\ncommit: [codex]\n"))
	if err := os.Remove(filepath.Join(root, ".codex/agents/reviewer.toml")); err != nil {
		t.Fatal(err)
	}

	settled("pull that removes a generated file")

	if strings.Contains(string(read(t, root, ".openlune/ownership.json")), "reviewer") {
		t.Fatal("the record still claims the removed file")
	}
}

// Launch settings hold this checkout's paths, so the listed rule leaves them
// under the record. A committing manifest writes none; a listed client only
// releases those saved before it committed.
func TestListedClientsLaunchSettingsKeepTheRecordsRules(t *testing.T) {
	command, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	launched := "version: \"0.1\"\nmcp:\n  probe:\n    transport: stdio\n    command: '" + command + "'\n"
	root, service := mcpFixture(t, launched)
	if _, err := (application.Service{Planner: service}).Apply(ctx, request(root, client.ClaudeCode)); err != nil {
		t.Fatal(err)
	}

	write(t, root, ".openlune/mcp.json", append(read(t, root, ".openlune/mcp.json"), ' '))
	write(t, root, "openlune/manifest.yaml", []byte(launched+"commit: [claude-code]\n"))
	if _, err := service.Plan(ctx, planning.Request{RepositoryRoot: root}); err == nil || !strings.Contains(err.Error(), ".openlune/mcp.json was changed after OpenLune wrote it") {
		t.Fatalf("edited launch settings: %v", err)
	}
}

// Copilot and Claude Code share .mcp.json, where only Claude Code cannot
// limit a server's tools. The run writes the entry once, for whichever the
// manifest lists first, and asks about the deviation either way.
func TestSharedOutputsDeviationNeedsAcceptanceInEitherOrder(t *testing.T) {
	probe := spec.Resource{
		Kind: spec.MCPKind,
		ID:   "probe",
	}

	for _, listed := range []string{"[copilot, claude-code]", "[claude-code, copilot]"} {
		t.Run(listed, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ncommit: "+listed+"\n"))
			service := planner(t)

			if _, err := (application.Service{Planner: service}).Apply(ctx, request(root, "")); err != nil {
				t.Fatal(err)
			}

			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ncommit: "+listed+"\nmcp:\n  probe:\n    transport: stdio\n    command: probe-mcp\n    tools: [read]\n"))
			added := plan(t, service, root, "")

			if deviations := added.UnacceptedDeviations; len(deviations) != 1 || deviations[0].Resource != probe {
				t.Fatalf("unaccepted deviations = %#v", deviations)
			}

			for _, setup := range added.Clients {
				if setup.ResourceActions[probe] != "create" {
					t.Errorf("%s: probe action %q", setup.Client, setup.ResourceActions[probe])
				}

				if unaccepted := len(setup.UnacceptedDeviations) != 0; unaccepted != (setup.Client == client.ClaudeCode) {
					t.Errorf("%s: unaccepted deviations %#v", setup.Client, setup.UnacceptedDeviations)
				}
			}
		})
	}
}

// pull makes the clone's working tree the upstream's, as a Git pull would,
// and keeps the clone's local records.
func pull(t *testing.T, upstream, clone string) {
	t.Helper()
	entries, err := os.ReadDir(clone)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if entry.Name() != ".openlune" {
			if err := os.RemoveAll(filepath.Join(clone, entry.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}

	tree := t.TempDir()
	if err := os.CopyFS(tree, os.DirFS(upstream)); err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(filepath.Join(tree, ".openlune")); err != nil {
		t.Fatal(err)
	}

	if err := os.CopyFS(clone, os.DirFS(tree)); err != nil {
		t.Fatal(err)
	}
}

// A checkout that applied pulls commits that regenerated the listed
// outputs. Recording what each pull left needs no review, also for a
// personal client that shares those outputs, and plan, verify and check
// agree on that.
func TestCheckoutFollowsPulledCommits(t *testing.T) {
	const listed = "commit: [codex, grok-build, claude-code, copilot]\n"
	instructions := "instructions:\n  project:\n    source: instructions.md\n"
	renamed := "instructions:\n  main:\n    source: instructions.md\n"
	skills := "skills:\n  repository-notes:\n    source: skills/repository-notes\n"
	third := "  third:\n    source: skills/third\n"
	docs := "mcp:\n  docs:\n    transport: http\n    url: https://docs.example.invalid/mcp\n"
	steps := []struct {
		name     string
		manifest string
		sources  map[string]string
		// shared marks steps whose outputs a personal Antigravity also
		// renders; its MCP entries are its own.
		shared bool
	}{
		{
			name:     "pull that adds a file",
			manifest: instructions + skills + third,
			sources:  map[string]string{"skills/third/SKILL.md": "---\nname: third\ndescription: A third skill.\n---\nFirst.\n"},
			shared:   true,
		},
		{
			name:     "pull that changes a file",
			manifest: instructions + skills + third,
			sources:  map[string]string{"skills/third/SKILL.md": "---\nname: third\ndescription: A third skill.\n---\nSecond.\n"},
			shared:   true,
		},
		{
			name:     "pull that renames a resource",
			manifest: renamed + skills + third,
			shared:   true,
		},
		{
			name:     "pull that removes a file",
			manifest: renamed + skills,
			shared:   true,
		},
		{
			name:     "pull that adds a shared-document entry",
			manifest: renamed + skills + docs,
		},
		{
			name:     "pull that changes a shared-document entry",
			manifest: renamed + skills + strings.Replace(docs, "docs.example", "search.example", 1),
		},
	}

	for _, personal := range []client.ID{"", client.Antigravity} {
		t.Run("personal "+string(personal), func(t *testing.T) {
			upstream := fixture(t)
			write(t, upstream, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"+instructions+skills+listed))
			service := planner(t)
			applier := application.Service{Planner: service}

			if _, err := applier.Apply(ctx, request(upstream, "")); err != nil {
				t.Fatal(err)
			}

			clone := t.TempDir()
			pull(t, upstream, clone)

			if _, err := applier.Apply(ctx, request(clone, personal)); err != nil {
				t.Fatal(err)
			}

			for _, step := range steps {
				if personal != "" && !step.shared {
					continue
				}

				write(t, upstream, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"+step.manifest+listed))
				for name, content := range step.sources {
					write(t, upstream, filepath.Join("openlune", name), []byte(content))
				}

				if _, err := applier.Apply(ctx, request(upstream, "")); err != nil {
					t.Fatalf("%s upstream: %v", step.name, err)
				}

				pull(t, upstream, clone)
				result, err := service.Plan(ctx, planning.Request{
					RepositoryRoot: clone,
					Client:         personal,
				})
				if err != nil {
					t.Fatalf("%s: %v", step.name, err)
				}

				if len(result.Changes) != 0 || len(result.UnacceptedDeviations) != 0 || !result.OwnershipChanged || !result.RecordOnly {
					t.Fatalf("%s: %d changes, unaccepted %v, ownership changed %t, record only %t", step.name, len(result.Changes), result.UnacceptedDeviations, result.OwnershipChanged, result.RecordOnly)
				}

				if findings := verifyFindings(t, service, clone, personal); len(findings) != 0 {
					t.Fatalf("%s: verify %#v", step.name, findings)
				}

				checked, err := service.Check(ctx, planning.CheckRequest{RepositoryRoot: clone})
				if err != nil {
					t.Fatal(err)
				}

				for _, check := range checked.Clients {
					if check.Err != nil || len(check.Stale) != 0 {
						t.Fatalf("%s: check of %s: %v, stale %#v", step.name, check.Client, check.Err, check.Stale)
					}
				}

				if _, err := applier.Apply(ctx, request(clone, personal)); err != nil {
					t.Fatalf("%s: %v", step.name, err)
				}

				if again := plan(t, service, clone, personal); again.OwnershipChanged {
					t.Fatalf("%s: apply left the record to update", step.name)
				}
			}
		})
	}
}
