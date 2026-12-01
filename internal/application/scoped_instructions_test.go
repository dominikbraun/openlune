package application_test

import (
	"encoding/json"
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

// A checkout that applied the project-wide entry pulls a manifest that moves
// the role to another ID. The output stays where it is, so each client's
// claim follows the new entry and nothing is written for it.
func TestProjectWideOutputFollowsTheEntryThatRendersItNow(t *testing.T) {
	project := "instructions:\n  project:\n    source: instructions.md\n"
	renamed := "instructions:\n  main:\n    source: instructions.md\n"
	scoped := renamed + "  project:\n    source: instructions.md\n    paths: [\"web/**\"]\n"
	copilot := []client.ID{client.Copilot}

	for _, test := range []struct {
		name     string
		commit   string
		manifest string
		clients  []client.ID
		path     string
		created  []string
	}{
		{
			name:     "renamed without commit",
			manifest: renamed,
			clients:  copilot,
			path:     ".github/copilot-instructions.md",
		},
		{
			name:     "renamed beside listed clients",
			commit:   "commit: [codex, claude-code]\n",
			manifest: renamed,
			clients:  copilot,
			path:     ".github/copilot-instructions.md",
		},
		{
			name:     "renamed in a file two clients share",
			manifest: renamed,
			clients: []client.ID{
				client.Codex,
				client.GrokBuild,
			},
			path: "AGENTS.md",
		},
		{
			name:     "scoped and replaced",
			manifest: scoped,
			clients:  copilot,
			path:     ".github/copilot-instructions.md",
			created:  []string{"create .github/instructions/project.instructions.md"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixture(t)
			service := planner(t)
			applier := application.Service{Planner: service}
			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"+project+test.commit))

			for _, id := range test.clients {
				if _, err := applier.Apply(ctx, request(root, id)); err != nil {
					t.Fatal(err)
				}
			}

			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"+test.manifest+test.commit))

			for _, id := range test.clients {
				pulled := plan(t, service, root, id)
				var changes []string

				for _, change := range pulled.Changes {
					changes = append(changes, change.Action+" "+change.File.Path)
				}

				if !slices.Equal(changes, test.created) || !pulled.OwnershipChanged {
					t.Fatalf("%s pulled plan: changes %v, ownership changed %t", id, changes, pulled.OwnershipChanged)
				}

				if _, err := applier.Apply(ctx, request(root, id)); err != nil {
					t.Fatal(err)
				}
			}

			var ownership planning.Ownership
			if err := json.Unmarshal(read(t, root, planning.OwnershipPath), &ownership); err != nil {
				t.Fatal(err)
			}

			projectWide := slices.IndexFunc(ownership.Records, func(record planning.Record) bool {
				return record.Path == test.path
			})
			if projectWide < 0 || len(ownership.Records[projectWide].Claims) != len(test.clients) {
				t.Fatalf("project-wide record: %#v", ownership.Records)
			}

			for id, resource := range ownership.Records[projectWide].Claims {
				if resource.ID != "main" {
					t.Fatalf("%s claim on %s: %#v", id, test.path, resource)
				}
			}

			for _, id := range test.clients {
				if again := plan(t, service, root, id); len(again.Changes) != 0 || again.OwnershipChanged {
					t.Fatalf("%s converged plan: %#v", id, again)
				}
			}
		})
	}
}
