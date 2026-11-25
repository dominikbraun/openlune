package application_test

import (
	"slices"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestScopedInstructionsArePublishedAndRemovedAsTheirOwnResources(t *testing.T) {
	root := fixture(t)
	planner := planner(t)
	service := application.Service{Planner: planner}
	req := request(root, client.ClaudeCode)
	project := spec.Resource{
		Kind: spec.InstructionsKind,
		ID:   "project",
	}
	frontend := spec.Resource{
		Kind: spec.InstructionsKind,
		ID:   "frontend",
	}

	write(t, root, "openlune/frontend.md", []byte("Frontend guidance.\n"))
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\n  frontend:\n    source: frontend.md\n    paths: [\"web/**\"]\n"))

	reviewed := plan(t, planner, root, client.ClaudeCode)
	if reviewed.ResourceActions[project] != "create" || reviewed.ResourceActions[frontend] != "create" {
		t.Fatalf("plan did not review each entry: %#v", reviewed.ResourceActions)
	}

	if _, err := service.Apply(ctx, req); err != nil {
		t.Fatal(err)
	}

	if string(read(t, root, ".claude/rules/frontend.md")) != "---\npaths: [\"web/**\"]\n---\n\nFrontend guidance.\n" || !slices.Contains(ownedIdentities(t, root), ".claude/rules/frontend.md") {
		t.Fatal("scoped instructions were not published and owned")
	}

	projectInstructions := read(t, root, "CLAUDE.md")
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\n"))

	reviewed, err := planner.Plan(ctx, planning.Request{
		RepositoryRoot: root,
		Client:         client.ClaudeCode,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(reviewed.Changes) != 1 || reviewed.Changes[0].File.Path != ".claude/rules/frontend.md" || reviewed.ResourceActions[frontend] != "remove" || reviewed.ResourceActions[project] != "" {
		t.Fatalf("removing one entry did not review only its file: %#v", reviewed)
	}

	if _, err := service.Apply(ctx, req); err != nil {
		t.Fatal(err)
	}

	if exists(t, root, ".claude/rules/frontend.md") || string(read(t, root, "CLAUDE.md")) != string(projectInstructions) {
		t.Fatal("removal touched the wrong instructions")
	}

	assertConverged(t, service, req)
}

func TestScopedInstructionsThatBecomeUnexpressedStayDeclared(t *testing.T) {
	root := fixture(t)
	planner := planner(t)
	service := application.Service{Planner: planner}
	frontend := spec.Resource{
		Kind: spec.InstructionsKind,
		ID:   "frontend",
	}

	write(t, root, "openlune/frontend.md", []byte("Frontend guidance.\n"))
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  frontend:\n    source: frontend.md\n    paths: [\"web/**\"]\n"))

	if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal(err)
	}

	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  frontend:\n    source: frontend.md\n    paths: [\"web/**/*.{ts,tsx}\"]\n"))

	reviewed := plan(t, planner, root, client.Copilot)
	if len(reviewed.Removed) != 1 || reviewed.ResourceActions[frontend] != "update" {
		t.Fatalf("entry that lost its output was not reviewed as an update: removed=%#v actions=%#v", reviewed.Removed, reviewed.ResourceActions)
	}
}
