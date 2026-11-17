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
	"github.com/dominikbraun/openlune/internal/adapter/antigravity"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/codex"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/adapter/cursor"
	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/verification"
)

var ctx = context.Background()

func planner(t *testing.T) planning.Service {
	t.Helper()
	registry, err := adapter.NewRegistry(copilot.Adapter{}, claudecode.Adapter{}, codex.Adapter{}, antigravity.Adapter{}, cursor.Adapter{})
	if err != nil {
		t.Fatal(err)
	}

	return planning.Service{
		Loader:   manifest.FileLoader{},
		Registry: registry,
	}
}

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", "")

	if err := os.CopyFS(filepath.Join(root, "openlune"), os.DirFS("../../example/openlune")); err != nil {
		t.Fatal(err)
	}

	// Keep configuration workflow tests independent of managed installation.
	if err := os.Rename(filepath.Join(root, "openlune/instructions-and-agents.yaml"), filepath.Join(root, "openlune/manifest.yaml")); err != nil {
		t.Fatal(err)
	}

	return root
}

func approved(context.Context, planning.Result) (bool, error) { return true, nil }

func request(root string, id client.ID) application.Request {
	return application.Request{
		RepositoryRoot: root,
		Client:         id,
		Confirm:        approved,
	}
}

func write(t *testing.T, root, name string, content []byte) {
	t.Helper()
	fullPath := filepath.Join(root, name)

	if err := os.MkdirAll(filepath.Dir(fullPath), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(fullPath, content, 0600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, root, name string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}

	return content
}

func plan(t *testing.T, service planning.Service, root string, id client.ID) planning.Result {
	t.Helper()
	result, err := service.Plan(ctx, planning.Request{
		RepositoryRoot: root,
		Client:         id,
	})
	if err != nil {
		t.Fatal(err)
	}

	return result
}

func TestCreateVerifyConvergeAndUpdateBothClients(t *testing.T) {
	for _, id := range []client.ID{client.Copilot, client.ClaudeCode} {
		t.Run(string(id), func(t *testing.T) {
			root := fixture(t)
			planner := planner(t)
			applier := application.Service{Planner: planner}
			before := plan(t, planner, root, id)

			if len(before.Changes) != 2 {
				t.Fatalf("changes = %d", len(before.Changes))
			}

			verify := verification.Service{Planner: planner}
			findings, err := verify.Verify(ctx, verification.Request{
				RepositoryRoot: root,
				Client:         id,
			})
			if err != nil || len(findings.Findings) != 2 {
				t.Fatalf("unapplied verify: %v %v", findings, err)
			}

			result, err := applier.Apply(ctx, request(root, id))
			if err != nil || result.Changed != 2 {
				t.Fatalf("apply: %#v %v", result, err)
			}

			findings, err = verify.Verify(ctx, verification.Request{
				RepositoryRoot: root,
				Client:         id,
			})
			if err != nil || len(findings.Findings) != 0 {
				t.Fatalf("verify: %v %v", findings, err)
			}

			after := plan(t, planner, root, id)

			if len(after.Changes) != 0 {
				t.Fatal("unchanged inputs did not converge")
			}

			names := []string{before.Changes[0].File.Path, before.Changes[1].File.Path, planning.OwnershipPath}
			infos := make([]os.FileInfo, len(names))

			for index, name := range names {
				infos[index], err = os.Stat(filepath.Join(root, name))
				if err != nil {
					t.Fatal(err)
				}
			}

			if _, err := applier.Apply(ctx, request(root, id)); err != nil {
				t.Fatal(err)
			}

			for index, name := range names {
				current, err := os.Stat(filepath.Join(root, name))
				if err != nil || !os.SameFile(infos[index], current) || !infos[index].ModTime().Equal(current.ModTime()) {
					t.Fatalf("no-change apply rewrote %s: %v", name, err)
				}
			}

			// Sources drive updates; existing native permissions survive replacement.
			write(t, root, "openlune/instructions.md", []byte("changed instructions\n"))
			updated := plan(t, planner, root, id)

			if len(updated.Changes) != 1 || updated.Changes[0].Action != "update" {
				t.Fatalf("update plan: %#v", updated.Changes)
			}

			if _, err := applier.Apply(ctx, request(root, id)); err != nil {
				t.Fatal(err)
			}

			if len(plan(t, planner, root, id).Changes) != 0 {
				t.Fatal("update did not converge")
			}
		})
	}
}

func TestEmptySetupConvergesAndCanAddFirstResource(t *testing.T) {
	for _, id := range []client.ID{client.Copilot, client.ClaudeCode} {
		t.Run(string(id), func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))
			planner := planner(t)
			service := application.Service{Planner: planner}
			verify := verification.Service{Planner: planner}
			verifyRequest := verification.Request{
				RepositoryRoot: root,
				Client:         id,
			}

			if result, err := service.Apply(ctx, request(root, id)); err != nil || result.Changed != 0 {
				t.Fatalf("apply empty setup: %+v %v", result, err)
			}

			if result, err := verify.Verify(ctx, verifyRequest); err != nil || len(result.Findings) != 0 {
				t.Fatalf("verify empty setup: %+v %v", result, err)
			}

			before := fileMetadata(t, root)
			if result, err := service.Apply(ctx, request(root, id)); err != nil || result.Changed != 0 || result.OwnershipChanged {
				t.Fatalf("reapply empty setup: %+v %v", result, err)
			}

			assertMetadata(t, before, fileMetadata(t, root))
			write(t, root, "openlune/instructions.md", []byte("Project instructions.\n"))
			write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  source: instructions.md\n"))
			if result, err := service.Apply(ctx, request(root, id)); err != nil || result.Changed != 1 {
				t.Fatalf("add first resource: %+v %v", result, err)
			}

			if result, err := verify.Verify(ctx, verifyRequest); err != nil || len(result.Findings) != 0 {
				t.Fatalf("verify first resource: %+v %v", result, err)
			}
		})
	}
}

func TestUnownedAndOwnedConflicts(t *testing.T) {
	for _, scenario := range []string{"identical-unowned", "different-unowned", "edited-owned", "missing-owned", "lost-state", "corrupt-state", "empty-state"} {
		t.Run(scenario, func(t *testing.T) {
			root := fixture(t)
			planner := planner(t)
			applier := application.Service{Planner: planner}
			initial := plan(t, planner, root, client.Copilot)
			target := initial.Changes[0].File.Path
			id := client.Copilot

			if strings.Contains(scenario, "unowned") {
				content := initial.Changes[0].After.Content

				if scenario == "different-unowned" {
					content = []byte("user content")
				}

				write(t, root, target, content)
			} else {
				if _, err := applier.Apply(ctx, request(root, id)); err != nil {
					t.Fatal(err)
				}

				switch scenario {
				case "edited-owned":
					write(t, root, target, []byte("local edit"))
				case "missing-owned":
					if err := os.Remove(filepath.Join(root, target)); err != nil {
						t.Fatal(err)
					}
				case "lost-state":
					if err := os.Remove(filepath.Join(root, planning.OwnershipPath)); err != nil {
						t.Fatal(err)
					}
				case "corrupt-state":
					write(t, root, planning.OwnershipPath, []byte("not json"))
				case "empty-state":
					write(t, root, planning.OwnershipPath, []byte("{}"))
				}
			}

			_, err := planner.Plan(ctx, planning.Request{
				RepositoryRoot: root,
				Client:         id,
			})

			if err == nil {
				t.Fatal("conflicting target or state accepted")
			}

			if _, err := applier.Apply(ctx, request(root, id)); err == nil {
				t.Fatal("conflicting target or state applied")
			}
		})
	}
}

func TestAgentIDRenameRetainsPreviousArtifact(t *testing.T) {
	root := fixture(t)
	planner := planner(t)
	applier := application.Service{Planner: planner}
	if _, err := applier.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal(err)
	}

	previousAgent := read(t, root, ".github/agents/reviewer.agent.md")
	content := strings.Replace(string(read(t, root, "openlune/manifest.yaml")), "  reviewer:\n", "  different:\n    name: reviewer\n", 1)
	write(t, root, "openlune/manifest.yaml", []byte(content))
	result := plan(t, planner, root, client.Copilot)
	if !reflect.DeepEqual(result.Retained, []string{".github/agents/reviewer.agent.md"}) || len(result.Changes) != 1 || result.Changes[0].File.Path != ".github/agents/different.agent.md" || result.Changes[0].File.Resource.ID != "different" {
		t.Fatalf("renamed ID adopted previous artifact: %#v", result)
	}

	if _, err := applier.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(previousAgent, read(t, root, ".github/agents/reviewer.agent.md")) {
		t.Fatal("renamed ID changed the retained artifact")
	}
}

func TestLegacyAgentFilenameIsRetained(t *testing.T) {
	root := fixture(t)
	planner := planner(t)
	applier := application.Service{Planner: planner}
	content := strings.Replace(string(read(t, root, "openlune/manifest.yaml")), "  reviewer:\n", "  reviewer:\n    name: legacy-reviewer\n", 1)
	write(t, root, "openlune/manifest.yaml", []byte(content))
	if _, err := applier.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal(err)
	}

	// Recreate the previous renderer's native-name-based file and ownership.
	currentPath := ".github/agents/reviewer.agent.md"
	legacyPath := ".github/agents/legacy-reviewer.agent.md"
	previousAgent := read(t, root, currentPath)
	if err := os.Rename(filepath.Join(root, currentPath), filepath.Join(root, legacyPath)); err != nil {
		t.Fatal(err)
	}

	var ownership planning.Ownership
	if err := json.Unmarshal(read(t, root, planning.OwnershipPath), &ownership); err != nil {
		t.Fatal(err)
	}

	for index := range ownership.Records {
		if ownership.Records[index].Path == currentPath {
			ownership.Records[index].Path = legacyPath
		}
	}

	encoded, err := json.Marshal(ownership)
	if err != nil {
		t.Fatal(err)
	}

	write(t, root, planning.OwnershipPath, encoded)
	result := plan(t, planner, root, client.Copilot)
	if !reflect.DeepEqual(result.Retained, []string{legacyPath}) || len(result.Changes) != 1 || result.Changes[0].File.Path != currentPath {
		t.Fatalf("legacy filename was not retained: %#v", result)
	}

	if _, err := applier.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(previousAgent, read(t, root, legacyPath)) || !bytes.Equal(previousAgent, read(t, root, currentPath)) {
		t.Fatal("legacy profile was lost or rewritten")
	}
}

func TestRemovedResourcesRetainArtifactsAndOwnership(t *testing.T) {
	root := fixture(t)
	planner := planner(t)
	applier := application.Service{Planner: planner}

	if _, err := applier.Apply(ctx, request(root, client.ClaudeCode)); err != nil {
		t.Fatal(err)
	}

	previousOwnership := read(t, root, planning.OwnershipPath)
	previousAgent := read(t, root, ".claude/agents/reviewer.md")
	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\ninstructions:\n  source: instructions.md\n"))
	result := plan(t, planner, root, client.ClaudeCode)

	if len(result.Changes) != 0 || !reflect.DeepEqual(result.Retained, []string{".claude/agents/reviewer.md"}) {
		t.Fatalf("removed resource was not retained: %#v", result)
	}

	if _, err := applier.Apply(ctx, request(root, client.ClaudeCode)); err != nil {
		t.Fatal(err)
	}

	if string(previousOwnership) != string(read(t, root, planning.OwnershipPath)) || string(previousAgent) != string(read(t, root, ".claude/agents/reviewer.md")) {
		t.Fatal("removed resource/state was modified")
	}

	write(t, root, "openlune/manifest.yaml", []byte("version: \"0.1\"\n"))
	result = plan(t, planner, root, client.ClaudeCode)
	if len(result.Changes) != 0 || !reflect.DeepEqual(result.Retained, []string{".claude/agents/reviewer.md", "CLAUDE.md"}) {
		t.Fatalf("removing final declaration did not retain artifacts: %#v", result)
	}

	before := fileMetadata(t, root)
	if result, err := applier.Apply(ctx, request(root, client.ClaudeCode)); err != nil || result.Changed != 0 || result.OwnershipChanged {
		t.Fatalf("apply after removing final declaration: %+v %v", result, err)
	}

	assertMetadata(t, before, fileMetadata(t, root))
}

func TestConfirmationRequired(t *testing.T) {
	root := fixture(t)
	planner := planner(t)
	service := application.Service{Planner: planner}
	req := request(root, client.ClaudeCode)
	req.Confirm = nil

	if _, err := service.Apply(ctx, req); err == nil {
		t.Fatal("applied without confirmation")
	}

	req.Confirm = func(context.Context, planning.Result) (bool, error) { return false, nil }

	if _, err := service.Apply(ctx, req); err == nil {
		t.Fatal("cancelled apply succeeded")
	}

	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatal("unconfirmed apply wrote native instructions")
	}
}

func TestNativeAndStateContainment(t *testing.T) {
	for _, name := range []string{"CLAUDE.md", ".claude", ".openlune", ".openlune/ownership.json", ".openlune/transaction.json"} {
		t.Run(name, func(t *testing.T) {
			root, outside := fixture(t), t.TempDir()
			target := filepath.Join(root, name)

			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				t.Fatal(err)
			}

			outsideTarget := outside

			if strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".json") {
				outsideTarget = filepath.Join(outside, "target")

				if err := os.WriteFile(outsideTarget, []byte("user content"), 0600); err != nil {
					t.Fatal(err)
				}
			}

			if err := os.Symlink(outsideTarget, target); err != nil {
				t.Fatal(err)
			}

			service := application.Service{Planner: planner(t)}

			if _, err := service.Apply(ctx, request(root, client.ClaudeCode)); err == nil {
				t.Fatal("symlink accepted", name)
			}

			if outsideTarget != outside && string(read(t, outside, "target")) != "user content" {
				t.Fatal("outside target changed")
			}
		})
	}
}

func TestWorkflowWithSymlinkedManifestDirectory(t *testing.T) {
	for _, id := range []client.ID{client.ClaudeCode, client.Copilot} {
		for _, manifestPath := range []string{"", "shared/manifest.yaml"} {
			t.Run(string(id)+"/"+manifestPath, func(t *testing.T) {
				root := fixture(t)

				if err := os.Rename(filepath.Join(root, "openlune"), filepath.Join(root, "config")); err != nil {
					t.Fatal(err)
				}

				alias := "openlune"

				if manifestPath != "" {
					alias = "shared"
				}

				if err := os.Symlink("config", filepath.Join(root, alias)); err != nil {
					t.Fatal(err)
				}

				planner := planner(t)
				_, err := planner.Plan(ctx, planning.Request{
					RepositoryRoot: root,
					ManifestPath:   manifestPath,
					Client:         id,
				})
				if err != nil {
					t.Fatal(err)
				}

				service := application.Service{Planner: planner}
				req := request(root, id)
				req.ManifestPath = manifestPath

				if _, err := service.Apply(ctx, req); err != nil {
					t.Fatal(err)
				}

				verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
					RepositoryRoot: root,
					ManifestPath:   manifestPath,
					Client:         id,
				})
				if err != nil || len(verified.Findings) != 0 {
					t.Fatalf("verify through manifest alias: %#v %v", verified, err)
				}

				write(t, root, "config/openlune.lock", []byte("unsupported lock"))

				before := fileMetadata(t, root)

				if _, err := service.Apply(ctx, req); err != nil {
					t.Fatalf("obsolete lock affected apply: %v", err)
				}
				assertMetadata(t, before, fileMetadata(t, root))
			})
		}
	}
}

func TestChangesDuringReviewStopBeforeWrites(t *testing.T) {
	for _, mutation := range []string{"source", "target", "ownership", "attempt", "overlap"} {
		t.Run(mutation, func(t *testing.T) {
			root := fixture(t)
			req := request(root, client.ClaudeCode)
			req.Confirm = func(context.Context, planning.Result) (bool, error) {
				name := map[string]string{
					"source":    "openlune/agents/reviewer.md",
					"target":    ".claude/agents/reviewer.md",
					"ownership": planning.OwnershipPath,
					"attempt":   ".openlune/initialization.json",
					"overlap":   ".github/copilot-instructions.md",
				}[mutation]
				write(t, root, name, []byte("changed during review\n"))

				return true, nil
			}

			if _, err := (application.Service{Planner: planner(t)}).Apply(ctx, req); err == nil {
				t.Fatal("review change accepted")
			}

			if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); !os.IsNotExist(err) {
				t.Fatal("review change published native instructions")
			}
		})
	}
}

func TestPartialApplyRemovesPublishedFilesBeforeRetry(t *testing.T) {
	root := fixture(t)
	registry, err := adapter.NewRegistry(parentConflictAdapter{})
	if err != nil {
		t.Fatal(err)
	}

	service := application.Service{Planner: planning.Service{
		Loader:   manifest.FileLoader{},
		Registry: registry,
	}}
	result, err := service.Apply(ctx, request(root, client.ClaudeCode))
	if err == nil || result.Changed != 1 || !strings.Contains(err.Error(), "rollback restored or removed 1 of 1") {
		t.Fatalf("partial apply not reported: %+v, %v", result, err)
	}

	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatal("first output was not removed")
	}

	if _, err := os.Stat(filepath.Join(root, planning.OwnershipPath)); !os.IsNotExist(err) {
		t.Fatal("partial apply committed ownership")
	}

	ordinary := application.Service{Planner: planner(t)}

	if _, err := ordinary.Apply(ctx, request(root, client.ClaudeCode)); err != nil {
		t.Fatal("apply failed after rollback", err)
	}
}

// Conflicting parent/child outputs cause a real filesystem failure after the
// first write, without a production fault-injection interface.
type parentConflictAdapter struct{ claudecode.Adapter }

func (a parentConflictAdapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	result, err := a.Adapter.Compile(setup)
	if err != nil {
		return adapter.Compilation{}, err
	}

	result.Files[1].Path = "CLAUDE.md/reviewer.md"

	return result, nil
}

func (a parentConflictAdapter) AllowsNativePath(name string) bool {
	return a.Adapter.AllowsNativePath(name) || name == "CLAUDE.md/reviewer.md"
}

func TestLegacyJournalRequiresManualResolution(t *testing.T) {
	root := fixture(t)
	write(t, root, ".openlune/transaction.json", []byte("legacy transaction"))

	if _, err := (application.Service{Planner: planner(t)}).Apply(ctx, request(root, client.ClaudeCode)); err == nil || !strings.Contains(err.Error(), "resolve manually") {
		t.Fatalf("legacy transaction was ignored: %v", err)
	}

	if string(read(t, root, ".openlune/transaction.json")) != "legacy transaction" {
		t.Fatal("legacy journal was modified")
	}
}

func TestReviewIgnoresManifestComments(t *testing.T) {
	root := fixture(t)
	req := request(root, client.ClaudeCode)
	req.Confirm = func(context.Context, planning.Result) (bool, error) {
		content := append(read(t, root, "openlune/manifest.yaml"), []byte("\n# No behavior change.\n")...)
		write(t, root, "openlune/manifest.yaml", content)

		return true, nil
	}

	if _, err := (application.Service{Planner: planner(t)}).Apply(ctx, req); err != nil {
		t.Fatal("unchanged output required another review", err)
	}
}

func TestPermissionChangesArePreservedWithoutDrift(t *testing.T) {
	for _, id := range []client.ID{client.ClaudeCode, client.Copilot} {
		t.Run(string(id), func(t *testing.T) {
			root := fixture(t)
			planner := planner(t)
			service := application.Service{Planner: planner}
			initial := plan(t, planner, root, id)
			name := initial.Changes[0].File.Path

			if _, err := service.Apply(ctx, request(root, id)); err != nil {
				t.Fatal(err)
			}

			ownership := read(t, root, planning.OwnershipPath)

			if strings.Contains(string(ownership), "Mode") {
				t.Fatal("permissions were recorded in ownership")
			}

			if err := os.Chmod(filepath.Join(root, name), 0600); err != nil {
				t.Fatal(err)
			}

			if len(plan(t, planner, root, id).Changes) != 0 {
				t.Fatal("chmod caused configuration drift")
			}

			verified, err := (verification.Service{Planner: planner}).Verify(ctx, verification.Request{
				RepositoryRoot: root,
				Client:         id,
			})
			if err != nil || len(verified.Findings) != 0 {
				t.Fatalf("chmod failed verification: %+v, %v", verified, err)
			}

			if _, err := service.Apply(ctx, request(root, id)); err != nil {
				t.Fatal(err)
			}

			if string(read(t, root, planning.OwnershipPath)) != string(ownership) {
				t.Fatal("chmod rewrote ownership")
			}

			write(t, root, "openlune/instructions.md", []byte("Updated instructions.\n"))
			req := request(root, id)
			req.Confirm = func(context.Context, planning.Result) (bool, error) {
				return true, os.Chmod(filepath.Join(root, name), 0640)
			}

			if _, err := service.Apply(ctx, req); err != nil {
				t.Fatal("chmod during review blocked update", err)
			}

			info, err := os.Stat(filepath.Join(root, name))
			if err != nil || info.Mode().Perm() != 0640 {
				t.Fatalf("update did not preserve current permissions: %v, %v", info, err)
			}
		})
	}
}

func TestLegacyOwnershipIgnoresOldPermissionMetadata(t *testing.T) {
	root := fixture(t)
	service := application.Service{Planner: planner(t)}

	if _, err := service.Apply(ctx, request(root, client.ClaudeCode)); err != nil {
		t.Fatal(err)
	}

	var current planning.Ownership
	if err := json.Unmarshal(read(t, root, planning.OwnershipPath), &current); err != nil {
		t.Fatal(err)
	}

	legacy := map[string]any{
		"Version": 1,
		"Client":  client.ClaudeCode,
	}
	var records []map[string]any
	for _, record := range current.Records {
		records = append(records, map[string]any{
			"Resource": record.Claims[client.ClaudeCode],
			"Path":     record.Path,
			"SHA256":   record.SHA256,
			"Mode":     420,
		})
	}
	legacy["Records"] = records
	content, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, planning.OwnershipPath, content)
	if _, err := service.Apply(ctx, request(root, client.Copilot)); err == nil || !strings.Contains(err.Error(), "original --manifest") {
		t.Fatalf("legacy manifest path was guessed for another client: %v", err)
	}

	if !bytes.Equal(content, read(t, root, planning.OwnershipPath)) {
		t.Fatal("failed legacy switch changed ownership")
	}

	if result, err := service.Apply(ctx, request(root, client.ClaudeCode)); err != nil || !result.OwnershipChanged || result.Changed != 0 {
		t.Fatal("old permission metadata blocked apply", err)
	}

	if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
		t.Fatal("upgraded ownership blocked another client", err)
	}
}
