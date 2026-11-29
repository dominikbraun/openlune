package application_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/verification"
)

// withCRLF rewrites the named files with CRLF line endings.
func withCRLF(t *testing.T, root string, names ...string) {
	t.Helper()

	for _, name := range names {
		content := bytes.ReplaceAll(read(t, root, name), []byte("\r\n"), []byte("\n"))
		write(t, root, name, bytes.ReplaceAll(content, []byte("\n"), []byte("\r\n")))
	}
}

// crlfCheckout copies the committed tree of source as Git checks it out
// with core.autocrlf=true: every file has CRLF line endings, the manifest's
// sources and the generated files alike, and there are no local records.
func crlfCheckout(t *testing.T, source string) string {
	t.Helper()
	clone := t.TempDir()

	if err := os.CopyFS(clone, os.DirFS(source)); err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(filepath.Join(clone, ".openlune")); err != nil {
		t.Fatal(err)
	}

	err := filepath.WalkDir(clone, func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		relative, err := filepath.Rel(clone, name)
		if err != nil {
			return err
		}

		withCRLF(t, clone, relative)

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return clone
}

// staleOutputs runs check and returns the paths of the listed outputs it
// names, failing on a client that cannot be checked.
func staleOutputs(t *testing.T, service planning.Service, root string) []string {
	t.Helper()
	checked, err := service.Check(ctx, planning.CheckRequest{RepositoryRoot: root})
	if err != nil {
		t.Fatal(err)
	}

	var stale []string

	for _, check := range checked.Clients {
		if check.Err != nil {
			t.Fatalf("check of %s: %v", check.Client, check.Err)
		}

		for _, output := range check.Stale {
			stale = append(stale, output.Path)
		}
	}

	return stale
}

func findingPaths(findings []verification.Finding) []string {
	var paths []string

	for _, finding := range findings {
		paths = append(paths, finding.Path)
	}

	return paths
}

// A committing repository's checkout is up to date whichever line endings
// Git gave its sources and generated files, for plan, apply, verify and check.
func TestCommittedOutputsIgnoreLineEndings(t *testing.T) {
	const (
		frontmatterAgent = ".claude/agents/reviewer.md"
		codexAgent       = ".codex/agents/reviewer.toml"
		skillFile        = ".claude/skills/repository-notes/SKILL.md"
	)

	upstream := committedFixture(t, "[claude-code, codex]", "skills:\n  repository-notes:\n    source: skills/repository-notes\n")
	service := planner(t)
	applier := application.Service{Planner: service}

	if _, err := applier.Apply(ctx, request(upstream, "")); err != nil {
		t.Fatal(err)
	}

	checkout := crlfCheckout(t, upstream)

	for _, name := range []string{"openlune/agents/reviewer.md", frontmatterAgent, codexAgent} {
		if !bytes.Contains(read(t, checkout, name), []byte("\r\n")) {
			t.Fatalf("%s was not checked out with CRLF", name)
		}
	}

	// copyOf keeps each case's edits out of the others.
	copyOf := func(t *testing.T) string {
		t.Helper()
		root := t.TempDir()

		if err := os.CopyFS(root, os.DirFS(checkout)); err != nil {
			t.Fatal(err)
		}

		return root
	}

	// removals plans the manifest without its agent and returns the outputs
	// the plan removes.
	removals := func(t *testing.T, root string) []string {
		t.Helper()
		write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\r\ninstructions:\r\n  project:\r\n    source: instructions.md\r\nskills:\r\n  repository-notes:\r\n    source: skills/repository-notes\r\ncommit: [claude-code, codex]\r\n"))

		var removed []string

		for _, change := range plan(t, service, root, "").Changes {
			if change.Action == "remove" {
				removed = append(removed, change.File.Path)
			}
		}

		slices.Sort(removed)

		return removed
	}

	t.Run("fresh clone has nothing to apply", func(t *testing.T) {
		root := copyOf(t)
		fresh := plan(t, service, root, "")

		if len(fresh.Changes) != 0 || len(fresh.UnacceptedDeviations) != 0 || !fresh.RecordOnly || len(fresh.Clients[0].Replaced)+len(fresh.Clients[1].Replaced) != 0 {
			t.Fatalf("plan: %d changes, unaccepted %v, record only %t", len(fresh.Changes), fresh.UnacceptedDeviations, fresh.RecordOnly)
		}

		if findings := verifyFindings(t, service, root, ""); len(findings) != 0 {
			t.Fatalf("verify: %#v", findings)
		}

		if stale := staleOutputs(t, service, root); len(stale) != 0 {
			t.Fatalf("check: stale %v", stale)
		}

		recorded, err := applier.Apply(ctx, request(root, ""))
		if err != nil || recorded.Changed != 0 {
			t.Fatalf("apply: %#v, %v", recorded, err)
		}

		if again := plan(t, service, root, ""); len(again.Changes) != 0 || again.OwnershipChanged {
			t.Fatalf("recorded checkout: %d changes, ownership changed %t", len(again.Changes), again.OwnershipChanged)
		}
	})

	t.Run("personal client shares a listed output", func(t *testing.T) {
		root := copyOf(t)

		// Cursor reads the AGENTS.md the listed Codex renders.
		if _, err := applier.Apply(ctx, request(root, client.Cursor)); err != nil {
			t.Fatal(err)
		}

		if !bytes.Contains(read(t, root, "AGENTS.md"), []byte("\r\n")) {
			t.Fatal("apply rewrote a listed output that was up to date")
		}

		if again := plan(t, service, root, client.Cursor); len(again.Changes) != 0 || again.OwnershipChanged {
			t.Fatalf("converged run: %d changes, ownership changed %t", len(again.Changes), again.OwnershipChanged)
		}
	})

	t.Run("differing content", func(t *testing.T) {
		for _, name := range []string{frontmatterAgent, codexAgent} {
			root := copyOf(t)
			write(t, root, name, bytes.Replace(read(t, root, name), []byte("Review"), []byte("Skim"), 1))

			if paths := findingPaths(verifyFindings(t, service, root, "")); !reflect.DeepEqual(paths, []string{name}) {
				t.Fatalf("verify of an edited %s: %v", name, paths)
			}

			if stale := staleOutputs(t, service, root); !reflect.DeepEqual(stale, []string{name}) {
				t.Fatalf("check of an edited %s: %v", name, stale)
			}
		}
	})

	t.Run("skill files are compared byte for byte", func(t *testing.T) {
		root := copyOf(t)
		write(t, root, skillFile, bytes.ReplaceAll(read(t, root, skillFile), []byte("\r\n"), []byte("\n")))

		if paths := findingPaths(verifyFindings(t, service, root, "")); !reflect.DeepEqual(paths, []string{skillFile}) {
			t.Fatalf("verify: %v", paths)
		}

		if stale := staleOutputs(t, service, root); !reflect.DeepEqual(stale, []string{skillFile}) {
			t.Fatalf("check: %v", stale)
		}
	})

	t.Run("changed source is written as rendered", func(t *testing.T) {
		root := copyOf(t)

		if _, err := applier.Apply(ctx, request(root, "")); err != nil {
			t.Fatal(err)
		}

		write(t, root, "openlune/agents/reviewer.md", append(read(t, root, "openlune/agents/reviewer.md"), "Name every risk.\r\n"...))
		updated := plan(t, service, root, "")

		// The checkout recorded these outputs, so it replaces nothing unknown.
		if len(updated.Changes) != 2 || len(updated.Clients[0].Replaced)+len(updated.Clients[1].Replaced) != 0 {
			t.Fatalf("plan: %d changes, replaced %v %v", len(updated.Changes), updated.Clients[0].Replaced, updated.Clients[1].Replaced)
		}

		if _, err := applier.Apply(ctx, request(root, "")); err != nil {
			t.Fatal(err)
		}

		for _, name := range []string{frontmatterAgent, codexAgent} {
			if content := read(t, root, name); bytes.Contains(content, []byte("\r")) || !bytes.Contains(content, []byte("Name every risk.")) {
				t.Fatalf("%s = %q", name, content)
			}
		}

		// Git checks the committed files out again, with CRLF. They are
		// still the files this checkout recorded.
		withCRLF(t, root, frontmatterAgent, codexAgent)

		if again := plan(t, service, root, ""); len(again.Changes) != 0 || again.OwnershipChanged && !again.RecordOnly {
			t.Fatalf("checked out again: %d changes, ownership changed %t, record only %t", len(again.Changes), again.OwnershipChanged, again.RecordOnly)
		}

		if removed := removals(t, root); !reflect.DeepEqual(removed, []string{frontmatterAgent, codexAgent}) {
			t.Fatalf("removals = %v", removed)
		}
	})

	t.Run("removed declaration removes its outputs", func(t *testing.T) {
		root := copyOf(t)

		if _, err := applier.Apply(ctx, request(root, "")); err != nil {
			t.Fatal(err)
		}

		if removed := removals(t, root); !reflect.DeepEqual(removed, []string{frontmatterAgent, codexAgent}) {
			t.Fatalf("removals = %v", removed)
		}
	})

	// Recorded outputs are still this checkout's once the manifest no longer
	// lists their client, whether apply left them in place or wrote them
	// before Git checked them out again, and each client can be applied alone.
	for name, listed := range map[string]string{
		"stopping to commit": "",
		"unlisting a client": "commit: [claude-code]\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := copyOf(t)

			if _, err := applier.Apply(ctx, request(root, "")); err != nil {
				t.Fatal(err)
			}

			write(t, root, "openlune/agents/reviewer.md", append(read(t, root, "openlune/agents/reviewer.md"), "Name every risk.\r\n"...))

			if _, err := applier.Apply(ctx, request(root, "")); err != nil {
				t.Fatal(err)
			}

			withCRLF(t, root, frontmatterAgent, codexAgent)

			manifest := read(t, root, "openlune/manifest.yaml")
			write(t, root, "openlune/manifest.yaml", bytes.Replace(manifest, []byte("commit: [claude-code, codex]\r\n"), []byte(listed), 1))

			for _, id := range []client.ID{client.ClaudeCode, client.Codex} {
				if _, err := applier.Apply(ctx, request(root, id)); err != nil {
					t.Fatalf("apply for %s: %v", id, err)
				}

				if again := plan(t, service, root, id); len(again.Changes) != 0 || again.OwnershipChanged {
					t.Fatalf("converged %s: %d changes, ownership changed %t", id, len(again.Changes), again.OwnershipChanged)
				}
			}
		})
	}
}

// Without commit, sources keep their line endings. An output whose line
// endings alone changed is still OpenLune's and is written as rendered again;
// one whose content changed is a local edit.
func TestLocalOutputsKeepLineEndings(t *testing.T) {
	root := fixture(t)
	withCRLF(t, root, "openlune/agents/reviewer.md")
	service := planner(t)

	if _, err := (application.Service{Planner: service}).Apply(ctx, request(root, client.ClaudeCode)); err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(read(t, root, ".claude/agents/reviewer.md"), []byte("\r\n")) {
		t.Fatal("the agent's prompt lost its line endings")
	}

	withCRLF(t, root, "CLAUDE.md")
	restored := plan(t, service, root, client.ClaudeCode)

	if len(restored.Changes) != 1 || restored.Changes[0].File.Path != "CLAUDE.md" || restored.Changes[0].Action != "update" {
		t.Fatalf("output with changed line endings: %#v", restored.Changes)
	}

	write(t, root, "CLAUDE.md", append(read(t, root, "CLAUDE.md"), "Edited.\r\n"...))

	if _, err := service.Plan(ctx, planning.Request{
		RepositoryRoot: root,
		Client:         client.ClaudeCode,
	}); err == nil || !strings.Contains(err.Error(), "CLAUDE.md was changed or deleted after OpenLune wrote it") {
		t.Fatalf("edited output: %v", err)
	}
}
