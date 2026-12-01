package application_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/verification"
)

func TestClientsCoexistAndUpdateIndependently(t *testing.T) {
	root := fixture(t)
	planner := planner(t)
	service := application.Service{Planner: planner}
	for _, id := range []client.ID{client.Copilot, client.ClaudeCode} {
		if _, err := service.Apply(ctx, request(root, id)); err != nil {
			t.Fatal(err)
		}
	}

	var ownership planning.Ownership
	if err := json.Unmarshal(read(t, root, planning.OwnershipPath), &ownership); err != nil {
		t.Fatal(err)
	}

	if ownership.Version != 2 || len(ownership.Clients) != 2 || len(ownership.Records) != 4 {
		t.Fatalf("client ownership was not combined: %#v", ownership)
	}

	before := fileMetadata(t, root)
	for _, id := range []client.ID{client.ClaudeCode, client.Copilot} {
		result, err := service.Apply(ctx, request(root, id))
		if err != nil || result != (application.Result{}) {
			t.Fatalf("repeat apply for %s: %#v, %v", id, result, err)
		}

		verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
			RepositoryRoot: root,
			Client:         id,
		})
		if err != nil || len(verified.Findings) != 0 {
			t.Fatalf("verify %s: %#v, %v", id, verified, err)
		}
	}

	assertMetadata(t, before, fileMetadata(t, root))
	oldClaude := read(t, root, "CLAUDE.md")
	write(t, root, "openlune/instructions.md", []byte("Updated shared source.\n"))
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(read(t, root, "CLAUDE.md"), oldClaude) {
		t.Fatal("applying Copilot changed Claude's private output")
	}

	// Editing another client's private agent does not block this client.
	write(t, root, ".claude/agents/reviewer.md", []byte("User's private edit.\n"))
	write(t, root, "CLAUDE.md", []byte("Claude-only local edit.\n"))
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal("unrelated client agent blocked apply", err)
	}

	if _, err := service.Apply(ctx, request(root, client.ClaudeCode)); err == nil {
		t.Fatal("the owning client ignored its local edit")
	}
}

func TestClientsKeepDifferentManifestLocations(t *testing.T) {
	root := fixture(t)
	planner := planner(t)
	service := application.Service{Planner: planner}
	write(t, root, "other/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\n"))
	write(t, root, "other/instructions.md", []byte("Claude's instructions.\n"))
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal(err)
	}

	claude := request(root, client.ClaudeCode)
	claude.ManifestPath = "other/manifest.yaml"
	if _, err := service.Apply(ctx, claude); err != nil {
		t.Fatal(err)
	}

	var ownership planning.Ownership
	if err := json.Unmarshal(read(t, root, planning.OwnershipPath), &ownership); err != nil {
		t.Fatal(err)
	}

	if ownership.Clients[client.ClaudeCode].ManifestPath != "other/manifest.yaml" || ownership.Clients[client.Copilot].ManifestPath != "openlune/manifest.yaml" {
		t.Fatal("manifest locations were lost", ownership.Clients)
	}

	if err := os.Remove(filepath.Join(root, "other/manifest.yaml")); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal("a private client required another manifest", err)
	}
}

func TestClaudeSharesRestrictedExposureEntryWithCopilot(t *testing.T) {
	requirePOSIXFixture(t, "fixture requires /bin/cat")

	root, planner := mcpFixture(t, "version: \"0.1\"\nmcp:\n  echo:\n    transport: stdio\n    command: /bin/cat\n    tools: [visible]\n")
	service := application.Service{Planner: planner}
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal(err)
	}

	shared := read(t, root, ".mcp.json")
	if unaccepted := plan(t, planner, root, client.ClaudeCode).UnacceptedDeviations; len(unaccepted) != 1 || unaccepted[0].Resource.ID != "echo" {
		t.Fatalf("Claude's unfiltered exposure was not flagged: %#v", unaccepted)
	}

	if _, err := service.Apply(ctx, request(root, client.ClaudeCode)); err != nil {
		t.Fatal("restricted exposure blocked the shared entry", err)
	}

	if !bytes.Equal(read(t, root, ".mcp.json"), shared) {
		t.Fatal("Claude changed the restriction Copilot enforces")
	}
}

func TestDistinctMCPEntriesShareLaunchBookkeeping(t *testing.T) {
	requirePOSIXFixture(t, "fixture requires /bin/cat")

	root, planner := mcpFixture(t, "version: \"0.1\"\nmcp:\n  first:\n    transport: stdio\n    command: /bin/cat\n")
	service := application.Service{Planner: planner}
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal(err)
	}

	write(t, root, "claude/manifest.yaml", []byte("version: \"0.1\"\nmcp:\n  second:\n    transport: stdio\n    command: /bin/cat\n"))
	claude := request(root, client.ClaudeCode)
	claude.ManifestPath = "claude/manifest.yaml"
	if _, err := service.Apply(ctx, claude); err != nil {
		t.Fatal(err)
	}

	for _, req := range []application.Request{request(root, client.Copilot), claude} {
		if result, err := service.Apply(ctx, req); err != nil || result != (application.Result{}) {
			t.Fatalf("repeat MCP apply: %#v, %v", result, err)
		}
	}

	var ownership planning.Ownership
	if err := json.Unmarshal(read(t, root, planning.OwnershipPath), &ownership); err != nil {
		t.Fatal(err)
	}

	launchRecords := 0
	for _, record := range ownership.Records {
		if record.Path == ".openlune/mcp.json" {
			launchRecords++
			if len(record.Claims) != 2 {
				t.Fatal("launch bookkeeping did not retain both users")
			}
		}
	}

	if launchRecords != 1 {
		t.Fatal("launch bookkeeping was recorded more than once")
	}
}

func TestClientsCannotChangeEachOthersMCPBinding(t *testing.T) {
	requirePOSIXFixture(t, "fixture requires /bin/cat")

	root, planner := mcpFixture(t, "version: \"0.1\"\nmcp:\n  echo:\n    name: copilot-echo\n    transport: stdio\n    command: /bin/cat\n")
	service := application.Service{Planner: planner}
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal(err)
	}

	write(t, root, "claude/manifest.yaml", []byte("version: \"0.1\"\nmcp:\n  echo:\n    name: claude-echo\n    transport: stdio\n    command: /bin/cat\n    args: [different-input]\n"))
	claude := request(root, client.ClaudeCode)
	claude.ManifestPath = "claude/manifest.yaml"
	before := fileMetadata(t, root)
	if _, err := service.Apply(ctx, claude); err == nil || !strings.Contains(err.Error(), "shared output conflict at .openlune/mcp.json") {
		t.Fatalf("another client's saved MCP binding was replaced: %v", err)
	}

	assertMetadata(t, before, fileMetadata(t, root))
}

func TestManagedMCPClientsShareToolsWithIndependentLaunchSettings(t *testing.T) {
	t.Parallel()

	root, planner := mcpFixture(t, managedManifest)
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

	secondManifest := strings.Replace(managedManifest, "  managed:", "  second:", 1)
	secondManifest = strings.Replace(secondManifest, "${UNCHANGED}; $(literal)", "second environment", 1)
	write(t, root, "claude/manifest.yaml", []byte(secondManifest))
	claude := request(root, client.ClaudeCode)
	claude.ManifestPath = "claude/manifest.yaml"
	result, err := service.Apply(ctx, claude)
	if err != nil || result.Installed != 0 || *calls != 1 {
		t.Fatalf("second client's managed recipe: %#v, %v, calls=%d", result, err, *calls)
	}

	for _, req := range []application.Request{request(root, client.Copilot), claude} {
		if result, err := service.Apply(ctx, req); err != nil || result != (application.Result{}) || *calls != 1 {
			t.Fatalf("managed client reuse: %#v, %v, calls=%d", result, err, *calls)
		}
	}

	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}

	for id, literal := range map[string]string{"managed": "${UNCHANGED}; $(literal)", "second": "second environment"} {
		var output, errors bytes.Buffer
		if err := (mcp.Runner{Secrets: &launchSecrets{}}).Run(ctx, root, id, strings.NewReader("protocol\n"), &output, &errors); err != nil {
			t.Fatal(err)
		}

		if !strings.HasPrefix(output.String(), literal+"\n") || !strings.HasSuffix(output.String(), "protocol\n") || errors.Len() != 0 {
			t.Fatalf("client binding changed: %s / %s", &output, &errors)
		}
	}
}

func TestUnappliedMCPRemovalProtectsItsSavedBinding(t *testing.T) {
	requirePOSIXFixture(t, "fixture requires /bin/cat")

	firstManifest := "version: \"0.1\"\nmcp:\n  echo:\n    name: copilot-echo\n    transport: stdio\n    command: /bin/cat\n"
	root, planner := mcpFixture(t, firstManifest)
	service := application.Service{Planner: planner}
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal(err)
	}

	secondManifest := strings.Replace(firstManifest, "copilot-echo", "claude-echo", 1)
	write(t, root, "claude/manifest.yaml", []byte(secondManifest))
	claude := request(root, client.ClaudeCode)
	claude.ManifestPath = "claude/manifest.yaml"
	if _, err := service.Apply(ctx, claude); err != nil {
		t.Fatal(err)
	}

	// Claude renames the echo declaration and keeps its native name. Until
	// Claude applies, its published entry still launches through the echo ID.
	write(t, root, "claude/manifest.yaml", []byte(strings.Replace(secondManifest, "  echo:", "  other:", 1)))
	write(t, root, "openlune/manifest.yaml", []byte(firstManifest+"    args: [changed]\n"))
	before := fileMetadata(t, root)
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err == nil || !strings.Contains(err.Error(), "MCP server echo: that client's manifest no longer declares it") {
		t.Fatalf("another client's launch binding was replaced: %v", err)
	}

	assertMetadata(t, before, fileMetadata(t, root))

	// Applying Claude's rename moves its entry to the new ID and releases the
	// echo binding to Copilot, which still launches through it.
	write(t, root, "openlune/manifest.yaml", []byte(firstManifest))

	if _, err := service.Apply(ctx, claude); err != nil {
		t.Fatal(err)
	}

	var native struct {
		Servers map[string]struct {
			Args []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(read(t, root, ".mcp.json"), &native); err != nil {
		t.Fatal(err)
	}

	var launches struct {
		Servers map[string]json.RawMessage `json:"servers"`
	}
	if err := json.Unmarshal(read(t, root, mcp.LaunchPath), &launches); err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(native.Servers["claude-echo"].Args, "other") || len(launches.Servers) != 2 || launches.Servers["echo"] == nil {
		t.Fatalf("renamed entry or the other client's binding: %#v %v", native.Servers, launches.Servers)
	}

	write(t, root, "openlune/manifest.yaml", []byte(firstManifest+"    args: [changed]\n"))

	if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal("released binding still blocked its remaining client", err)
	}
}

func TestUnappliedMCPRemovalProtectsOnlyItsOwnBindings(t *testing.T) {
	requirePOSIXFixture(t, "fixture requires /bin/cat")

	firstManifest := "version: \"0.1\"\nmcp:\n  first:\n    name: copilot-first\n    transport: stdio\n    command: /bin/cat\n"
	root, planner := mcpFixture(t, firstManifest)
	service := application.Service{Planner: planner}
	copilot := request(root, client.Copilot)
	if _, err := service.Apply(ctx, copilot); err != nil {
		t.Fatal(err)
	}

	secondManifest := strings.ReplaceAll(strings.ReplaceAll(firstManifest, "  first:", "  second:"), "copilot-first", "claude-second")
	write(t, root, "claude/manifest.yaml", []byte(secondManifest))
	claude := request(root, client.ClaudeCode)
	claude.ManifestPath = "claude/manifest.yaml"
	if _, err := service.Apply(ctx, claude); err != nil {
		t.Fatal(err)
	}

	write(t, root, "claude/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\n"))
	write(t, root, "claude/instructions.md", []byte("Claude instructions.\n"))

	var beforeLaunches struct {
		Servers map[string]json.RawMessage `json:"servers"`
	}
	if err := json.Unmarshal(read(t, root, mcp.LaunchPath), &beforeLaunches); err != nil {
		t.Fatal(err)
	}

	thirdDeclaration := "  third:\n    name: copilot-third\n    transport: stdio\n    command: /bin/cat\n"
	write(t, root, "openlune/manifest.yaml", []byte(firstManifest+thirdDeclaration))
	if _, err := service.Apply(ctx, copilot); err != nil {
		t.Fatal("another client's bindings prevented adding an unrelated server", err)
	}

	var afterLaunches struct {
		Servers map[string]json.RawMessage `json:"servers"`
	}
	if err := json.Unmarshal(read(t, root, mcp.LaunchPath), &afterLaunches); err != nil {
		t.Fatal(err)
	}

	if len(afterLaunches.Servers) != 3 || !bytes.Equal(beforeLaunches.Servers["second"], afterLaunches.Servers["second"]) {
		t.Fatal("another client's binding changed or unrelated binding was not added", afterLaunches.Servers)
	}

	if result, err := service.Apply(ctx, copilot); err != nil || result != (application.Result{}) {
		t.Fatalf("repeat apply did not converge: %#v, %v", result, err)
	}

	verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
		RepositoryRoot: root,
		Client:         client.Copilot,
	})
	if err != nil || len(verified.Findings) != 0 {
		t.Fatalf("verify beside another client's bindings: %#v, %v", verified, err)
	}

	changedRetained := "  second:\n    name: copilot-second\n    transport: stdio\n    command: /bin/cat\n    args: [changed]\n"
	write(t, root, "openlune/manifest.yaml", []byte(firstManifest+thirdDeclaration+changedRetained))
	before := fileMetadata(t, root)
	if _, err := service.Apply(ctx, copilot); err == nil || !strings.Contains(err.Error(), "MCP server second: that client's manifest no longer declares it") {
		t.Fatalf("binding changed before its client applied the removal: %v", err)
	}

	assertMetadata(t, before, fileMetadata(t, root))
}

func TestClientsUpdateSharedManagedRecipe(t *testing.T) {
	t.Parallel()

	firstManifest := strings.Replace(managedManifest, "  managed:\n", "  managed:\n    name: copilot-managed\n", 1)
	secondManifest := strings.Replace(firstManifest, "copilot-managed", "claude-managed", 1)
	root, planner := mcpFixture(t, firstManifest)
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

	write(t, root, "openlune/claude.yaml", []byte(secondManifest))
	claude := request(root, client.ClaudeCode)
	claude.ManifestPath = "openlune/claude.yaml"
	if result, err := service.Apply(ctx, claude); err != nil || result.Installed != 0 || *calls != 1 {
		t.Fatalf("second client did not reuse the shared recipe: %#v, %v", result, err)
	}

	// Both manifests use the same server ID. Shared users must agree on the
	// changed recipe before a replacement environment can be installed.
	write(t, root, "openlune/manifest.yaml", []byte(strings.ReplaceAll(firstManifest, "candidate-channel", "another-channel")))
	write(t, root, "openlune/claude.yaml", []byte(strings.ReplaceAll(secondManifest, "candidate-channel", "incompatible-channel")))
	before := fileMetadata(t, root)
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err == nil || !strings.Contains(err.Error(), "shared output conflict") || *calls != 1 {
		t.Fatalf("different recipes agreed on a shared binding: %v, calls=%d", err, *calls)
	}

	assertMetadata(t, before, fileMetadata(t, root))
	write(t, root, "openlune/claude.yaml", []byte(strings.ReplaceAll(secondManifest, "candidate-channel", "another-channel")))
	reviews := 0
	updated := request(root, client.Copilot)
	updated.Confirm = func(context.Context, planning.Result) (bool, error) {
		reviews++
		return true, nil
	}
	result, err := service.Apply(ctx, updated)
	if err != nil || result.Installed != 1 || reviews != 1 || *calls != 2 {
		t.Fatalf("shared recipe update: %#v, reviews=%d, calls=%d, error=%v", result, reviews, *calls, err)
	}

	if result, err := service.Apply(ctx, claude); err != nil || result != (application.Result{}) || *calls != 2 {
		t.Fatalf("other client did not converge after shared update: %#v, %v", result, err)
	}
}

func TestPortableIDsApplyAndReloadOwnership(t *testing.T) {
	for _, target := range []client.ID{client.Copilot, client.ClaudeCode, client.Codex, client.Antigravity, client.GrokBuild} {
		t.Run(string(target), func(t *testing.T) {
			root := fixture(t)
			write(t, root, "openlune/manifest.yaml", []byte(`version: "0.1"
agents:
  2fa-helper:
    description: Review.
    instructions: instructions.md
  review_agent.v2:
    description: Review.
    instructions: instructions.md
skills:
  2fa-helper:
    source: skills/helper
mcp:
  my_server:
    transport: http
    url: https://example.com/mcp
`))
			write(t, root, "openlune/skills/helper/SKILL.md", []byte("---\nname: 2fa-helper\ndescription: Help.\n---\nHelp.\n"))
			service := application.Service{Planner: planner(t)}
			if _, err := service.Apply(ctx, request(root, target)); err != nil {
				t.Fatal(err)
			}
			result, err := service.Apply(ctx, request(root, target))
			if err != nil || result != (application.Result{}) {
				t.Fatalf("ownership reload: %#v, %v", result, err)
			}
		})
	}
}

func TestSkillDirectoryRestrictionIsClientSpecific(t *testing.T) {
	for _, target := range []client.ID{client.Copilot, client.ClaudeCode, client.GrokBuild} {
		t.Run(string(target), func(t *testing.T) {
			root := fixture(t)
			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\nskills:\n  my_skill:\n    source: skills/helper\n"))
			write(t, root, "openlune/skills/helper/SKILL.md", []byte("---\nname: my_skill\ndescription: Help.\n---\nHelp.\n"))
			service := application.Service{Planner: planner(t)}
			_, err := service.Apply(ctx, request(root, target))
			if target == client.GrokBuild {
				if err == nil || !strings.Contains(err.Error(), "Grok Build") || !strings.Contains(err.Error(), "lowercase") {
					t.Fatalf("missing native rule: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAgentFilenameRestrictionIsClientSpecific(t *testing.T) {
	for _, target := range []client.ID{client.Copilot, client.ClaudeCode} {
		t.Run(string(target), func(t *testing.T) {
			root := fixture(t)
			write(t, root, "openlune/manifest.yaml", []byte(`version: "0.1"
agents:
  review+helper:
    name: reviewer
    description: Review.
    instructions: instructions.md
`))
			service := application.Service{Planner: planner(t)}
			_, err := service.Apply(ctx, request(root, target))
			if target == client.Copilot {
				if err == nil || !strings.Contains(err.Error(), "Copilot") || !strings.Contains(err.Error(), "filenames") {
					t.Fatalf("missing native filename rule: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}
