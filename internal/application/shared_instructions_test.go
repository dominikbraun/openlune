package application_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/verification"
)

// Both clients discover the same instruction file. The decoration can model
// incompatible native encodings. Only instructions are rendered by this fixture.
type sharedInstructionsAdapter struct {
	id         client.ID
	file       string
	decoration string
}

func (a sharedInstructionsAdapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	compilation := adapter.Compilation{Client: a.Definition().Client}
	if setup.Instructions != nil {
		compilation.Files = []artifact.File{{
			Resource: spec.Resource{
				Kind: spec.InstructionsKind,
				ID:   "project",
			},
			Path:    a.file,
			Content: append([]byte(a.decoration), setup.Instructions["project"].Source.Content...),
		}}
	}

	return compilation, nil
}

func (a sharedInstructionsAdapter) Definition() adapter.Definition {
	return adapter.Definition{
		Client:           a.id,
		InstructionPaths: []string{a.file},
	}
}

func (a sharedInstructionsAdapter) AllowsNativePath(name string) bool { return name == a.file }

func sharedWorkflow(t *testing.T, decoration string) (string, application.Service) {
	t.Helper()
	registry, err := adapter.NewRegistry(
		sharedInstructionsAdapter{
			id:   client.Copilot,
			file: "AGENTS.md",
		},
		sharedInstructionsAdapter{
			id:         client.ClaudeCode,
			file:       "AGENTS.md",
			decoration: decoration,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return fixture(t), application.Service{Planner: planning.Service{
		Loader:   manifest.FileLoader{},
		Registry: registry,
	}}
}

func clientApply(root string, id client.ID, manifestPath string) application.Request {
	return application.Request{
		RepositoryRoot: root,
		Client:         id,
		ManifestPath:   manifestPath,
		Confirm: func(context.Context, planning.Result) (bool, error) {
			return true, nil
		},
	}
}

func TestSharedInstructionsRecordOneHashAndAllClientClaims(t *testing.T) {
	root, app := sharedWorkflow(t, "")
	manifestPath := "openlune/instructions-only.yaml"
	if _, err := app.Apply(context.Background(), clientApply(root, client.Copilot, manifestPath)); err != nil {
		t.Fatal(err)
	}

	before, err := os.Stat(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}

	verified, err := (verification.Service{Planner: app.Planner}).Verify(context.Background(), verification.Request{
		RepositoryRoot: root,
		Client:         client.ClaudeCode,
		ManifestPath:   manifestPath,
	})
	if err != nil || len(verified.Findings) != 1 || verified.Findings[0].Path != planning.OwnershipPath {
		t.Fatalf("unrecorded client usage passed verify: %#v, %v", verified, err)
	}

	refused := clientApply(root, client.ClaudeCode, manifestPath)
	refused.Confirm = func(context.Context, planning.Result) (bool, error) { return false, nil }
	previous := treeSnapshot(t, root)
	if _, err := app.Apply(context.Background(), refused); err == nil || !reflect.DeepEqual(previous, treeSnapshot(t, root)) {
		t.Fatal("refused sharing changed ownership", err)
	}

	result, err := app.Apply(context.Background(), clientApply(root, client.ClaudeCode, manifestPath))
	if err != nil || result.Changed != 0 || !result.OwnershipChanged {
		t.Fatalf("record second client: %#v, %v", result, err)
	}

	after, err := os.Stat(filepath.Join(root, "AGENTS.md"))
	if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf("adding a claim rewrote the native file: %v", err)
	}

	content, err := os.ReadFile(filepath.Join(root, planning.OwnershipPath))
	if err != nil {
		t.Fatal(err)
	}

	var ownership planning.Ownership
	if err := json.Unmarshal(content, &ownership); err != nil {
		t.Fatal(err)
	}

	if len(ownership.Records) != 1 || len(ownership.Records[0].Claims) != 2 {
		t.Fatalf("shared file was not represented once: %#v", ownership)
	}

	if err := os.WriteFile(filepath.Join(root, "openlune/instructions.md"), []byte("Updated for both clients.\n"), 0600); err != nil {
		t.Fatal(err)
	}

	if result, err := app.Apply(context.Background(), clientApply(root, client.Copilot, manifestPath)); err != nil || result.Changed != 1 {
		t.Fatalf("agreed shared update: %#v, %v", result, err)
	}

	for _, id := range []client.ID{client.Copilot, client.ClaudeCode} {
		verified, err := (verification.Service{Planner: app.Planner}).Verify(context.Background(), verification.Request{
			RepositoryRoot: root,
			Client:         id,
			ManifestPath:   manifestPath,
		})
		if err != nil || len(verified.Findings) != 0 {
			t.Fatalf("verify shared update for %s: %#v, %v", id, verified, err)
		}

		if result, err := app.Apply(context.Background(), clientApply(root, id, manifestPath)); err != nil || result != (application.Result{}) {
			t.Fatalf("unchanged shared apply: %#v, %v", result, err)
		}
	}

	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("Local edit shared by both clients.\n"), 0600); err != nil {
		t.Fatal(err)
	}

	for _, id := range []client.ID{client.Copilot, client.ClaudeCode} {
		if _, err := app.Apply(context.Background(), clientApply(root, id, manifestPath)); err == nil || !strings.Contains(err.Error(), "changed or deleted after OpenLune wrote it") {
			t.Fatalf("shared local edit was not protected for %s: %v", id, err)
		}
	}
}

func TestSharedInstructionsRejectIncompatibleNativeContents(t *testing.T) {
	root, app := sharedWorkflow(t, "Client-specific header.\n")
	if _, err := app.Apply(context.Background(), clientApply(root, client.Copilot, "openlune/instructions-only.yaml")); err != nil {
		t.Fatal(err)
	}

	before := treeSnapshot(t, root)
	if _, err := app.Apply(context.Background(), clientApply(root, client.ClaudeCode, "openlune/instructions-only.yaml")); err == nil || !strings.Contains(err.Error(), "shared output conflict") {
		t.Fatalf("incompatible shared encoding was accepted: %v", err)
	}

	if !reflect.DeepEqual(before, treeSnapshot(t, root)) {
		t.Fatal("conflicting apply changed files")
	}
}

func TestSharedUpdatesCheckOtherManifestsAndRetainedClaims(t *testing.T) {
	root, app := sharedWorkflow(t, "")
	first := clientApply(root, client.Copilot, "openlune/instructions-only.yaml")
	second := clientApply(root, client.ClaudeCode, "other/manifest.yaml")
	if err := os.Mkdir(filepath.Join(root, "other"), 0700); err != nil {
		t.Fatal(err)
	}

	source, err := os.ReadFile(filepath.Join(root, "openlune/instructions.md"))
	if err != nil {
		t.Fatal(err)
	}

	write := func(name string, content []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("other/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\n"))
	write("other/instructions.md", source)
	for _, request := range []application.Request{first, second} {
		if _, err := app.Apply(context.Background(), request); err != nil {
			t.Fatal(err)
		}
	}

	write("other/instructions.md", []byte("A different requirement.\n"))
	before := treeSnapshot(t, root)
	if _, err := app.Apply(context.Background(), first); err == nil || !strings.Contains(err.Error(), "shared output conflict") {
		t.Fatalf("other manifest's current requirements were ignored: %v", err)
	}

	if !reflect.DeepEqual(before, treeSnapshot(t, root)) {
		t.Fatal("failed shared agreement published changes")
	}

	write("openlune/instructions.md", []byte("A different requirement.\n"))
	if _, err := app.Apply(context.Background(), first); err != nil {
		t.Fatal("aligned manifests could not update", err)
	}

	first.Confirm = func(context.Context, planning.Result) (bool, error) {
		write("other/instructions.md", []byte("Changed during review.\n"))
		return true, nil
	}
	if _, err := app.Apply(context.Background(), first); err == nil || !strings.Contains(err.Error(), "shared output conflict") {
		t.Fatalf("shared requirement changed during review: %v", err)
	}

	// Removing the declaration retains its existing claim and bytes. It cannot
	// silently authorize another client to rewrite that retained output.
	write("other/manifest.yaml", []byte("version: \"0.1\"\nagents:\n  placeholder:\n    description: Keep a valid fixture manifest.\n    instructions: instructions.md\n"))
	first.Confirm = func(context.Context, planning.Result) (bool, error) { return true, nil }
	write("openlune/instructions.md", []byte("Cannot change a retained requirement.\n"))
	if _, err := app.Apply(context.Background(), first); err == nil || !strings.Contains(err.Error(), "shared output conflict") {
		t.Fatalf("retained claim did not protect shared content: %v", err)
	}

	content, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil || !bytes.Equal(content, []byte("A different requirement.\n")) {
		t.Fatalf("shared conflict changed applied content: %q, %v", content, err)
	}
}
