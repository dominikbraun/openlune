package application_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/verification"
)

func skillFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", "")
	t.Setenv("OPENLUNE_SKILL_MARKER", filepath.Join(root, "skill-script-ran"))

	if err := os.CopyFS(root, os.DirFS("../adapter/testdata/skills/source")); err != nil {
		t.Fatal(err)
	}

	return root
}

func skillDirectory(id client.ID) string {
	if id == client.ClaudeCode {
		return ".claude/skills"
	}

	return ".github/skills"
}

func TestSkillWorkflowPublicationUpdatesAndRetention(t *testing.T) {
	requirePOSIXFixture(t, "requires POSIX execute-bit preservation")

	for _, clientID := range []client.ID{client.Copilot, client.ClaudeCode} {
		t.Run(string(clientID), func(t *testing.T) {
			root := skillFixture(t)
			planner := planner(t)
			service := application.Service{Planner: planner}
			verifier := verification.Service{Planner: planner}
			nativeRoot := skillDirectory(clientID) + "/review-workflow"
			script := nativeRoot + "/scripts/check.sh"
			sourceScript := "openlune/skills/review/scripts/check.sh"
			initial := plan(t, planner, root, clientID)

			if len(initial.Changes) != 5 {
				t.Fatalf("fresh skill changes = %d", len(initial.Changes))
			}

			result, err := service.Apply(ctx, request(root, clientID))
			if err != nil || result.Changed != 5 {
				t.Fatalf("fresh apply: %#v, %v", result, err)
			}

			for _, file := range initial.Compilation.Files {
				if string(read(t, root, file.Path)) != string(file.Content) {
					t.Fatalf("source bytes changed at %s", file.Path)
				}

				info, err := os.Stat(filepath.Join(root, file.Path))
				mode := os.FileMode(0644)
				if *file.Executable {
					mode = 0755
				}

				if err != nil || info.Mode().Perm() != mode {
					t.Fatalf("new mode at %s: %v, %v", file.Path, info, err)
				}
			}

			write(t, root, nativeRoot+"/user-owned.txt", []byte("Unrelated file."))
			before := treeSnapshot(t, root)
			result, err = service.Apply(ctx, request(root, clientID))
			if err != nil || result.Changed != 0 || result.OwnershipChanged || !sameSnapshot(before, treeSnapshot(t, root)) {
				t.Fatalf("repeat apply wrote files: %#v, %v", result, err)
			}

			verified, err := verifier.Verify(ctx, verification.Request{
				RepositoryRoot: root,
				Client:         clientID,
			})
			if err != nil || len(verified.Findings) != 0 || !sameSnapshot(before, treeSnapshot(t, root)) {
				t.Fatalf("offline verify: %#v, %v", verified, err)
			}

			// Metadata renames keep the ID-based output. Added and changed files
			// are reviewed separately, while the resource's status stays update.
			content := strings.ReplaceAll(string(read(t, root, "openlune/skills/review/SKILL.md")), "Review Changes", "Inspect Changes")
			write(t, root, "openlune/skills/review/SKILL.md", []byte(content))
			write(t, root, "openlune/skills/review/references/guide.md", []byte("Updated guidance."))
			write(t, root, "openlune/skills/review/z-new.bin", []byte{0, 255, 1})
			updated := plan(t, planner, root, clientID)
			if len(updated.Changes) != 3 || updated.ResourceActions[spec.Resource{Kind: spec.SkillKind, ID: "review-workflow"}] != "update" {
				t.Fatalf("source changes = %#v", updated)
			}

			if _, err := service.Apply(ctx, request(root, clientID)); err != nil {
				t.Fatal(err)
			}

			if err := os.Chmod(filepath.Join(root, sourceScript), 0644); err != nil {
				t.Fatal(err)
			}

			modePlan := plan(t, planner, root, clientID)
			if len(modePlan.Changes) != 1 || modePlan.Changes[0].File.Path != script || *modePlan.Changes[0].After.Executable {
				t.Fatalf("execute-only change was lost: %#v", modePlan.Changes)
			}

			result, err = service.Apply(ctx, request(root, clientID))
			info, statError := os.Stat(filepath.Join(root, script))
			if err != nil || result.Changed != 1 || statError != nil || info.Mode().Perm() != 0655 {
				t.Fatalf("execute-only update: %#v, %v, %v", result, err, statError)
			}

			// Untracked permission changes do not cause drift or repeat writes.
			if err := os.Chmod(filepath.Join(root, script), 0600); err != nil {
				t.Fatal(err)
			}

			before = treeSnapshot(t, root)
			result, err = service.Apply(ctx, request(root, clientID))
			if err != nil || result.Changed != 0 || !sameSnapshot(before, treeSnapshot(t, root)) {
				t.Fatalf("unrelated permission change caused writes: %#v, %v", result, err)
			}

			if err := os.Remove(filepath.Join(root, sourceScript)); err != nil {
				t.Fatal(err)
			}

			write(t, root, "openlune/manifest.yaml", []byte("version: '0.1'\nskills:\n  review-workflow: {source: skills/review}\n"))
			removed := plan(t, planner, root, clientID)
			if len(removed.RetainedResources) != 2 || len(removed.Changes) != 0 {
				t.Fatalf("removed script and skill were not retained: %#v", removed)
			}

			if _, err := service.Apply(ctx, request(root, clientID)); err != nil {
				t.Fatal(err)
			}

			if err := os.Chmod(filepath.Join(root, script), 0700); err != nil {
				t.Fatal(err)
			}

			if _, err := verifier.Verify(ctx, verification.Request{RepositoryRoot: root, Client: clientID}); err == nil || !strings.Contains(err.Error(), "owner-execute") {
				t.Fatalf("retained execute drift was ignored: %v", err)
			}

			if err := os.Chmod(filepath.Join(root, script), 0600); err != nil {
				t.Fatal(err)
			}

			write(t, root, "openlune/manifest.yaml", []byte("version: '0.1'\ninstructions: {source: instructions.md}\n"))
			write(t, root, "openlune/instructions.md", []byte("Project guidance."))
			removedAll := plan(t, planner, root, clientID)
			if len(removedAll.RetainedResources) != 6 {
				t.Fatalf("removed skill ownership was lost: %d", len(removedAll.RetainedResources))
			}

			if _, err := service.Apply(ctx, request(root, clientID)); err != nil {
				t.Fatal(err)
			}

			if _, err := os.Stat(filepath.Join(root, "skill-script-ran")); !os.IsNotExist(err) {
				t.Fatal("apply or verify executed a skill script")
			}
		})
	}
}

func TestSkillSecondClientKeepsIndependentOutputs(t *testing.T) {
	requirePOSIXFixture(t, "requires POSIX execute-bit preservation")

	root := skillFixture(t)
	planner := planner(t)
	service := application.Service{Planner: planner}

	for _, clientID := range []client.ID{client.Copilot, client.ClaudeCode} {
		if result, err := service.Apply(ctx, request(root, clientID)); err != nil || result.Changed != 5 {
			t.Fatalf("apply %s: %#v, %v", clientID, result, err)
		}
	}

	if len(plan(t, planner, root, client.Copilot).NextOwnership.Records) != 10 {
		t.Fatal("second client replaced the first client's ownership")
	}

	claudePath := filepath.Join(root, ".claude/skills/review-workflow/scripts/check.sh")
	if err := os.Chmod(claudePath, 0644); err != nil {
		t.Fatal(err)
	}

	before := treeSnapshot(t, root)
	if result, err := service.Apply(ctx, request(root, client.Copilot)); err != nil || result.Changed != 0 || !sameSnapshot(before, treeSnapshot(t, root)) {
		t.Fatalf("private edits for another client blocked or changed Copilot: %#v, %v", result, err)
	}

	if _, err := planner.Plan(ctx, planning.Request{RepositoryRoot: root, Client: client.ClaudeCode}); err == nil {
		t.Fatal("Claude's own execute drift was not protected")
	}
}

func TestSkillReviewChangesStopPublication(t *testing.T) {
	for _, change := range []string{"source bytes", "source addition", "source removal", "source execute", "native execute", "cancel", "decline"} {
		t.Run(change, func(t *testing.T) {
			if change == "source execute" || change == "native execute" {
				requirePOSIXFixture(t, "requires POSIX permission bits")
			}

			root := skillFixture(t)
			planner := planner(t)
			service := application.Service{Planner: planner}

			if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
				t.Fatal(err)
			}

			write(t, root, "openlune/skills/review/references/guide.md", []byte("Pending change."))
			before := skillOutputSnapshot(t, root)
			operationContext, cancel := context.WithCancel(ctx)
			defer cancel()
			req := request(root, client.Copilot)
			req.Confirm = func(context.Context, planning.Result) (bool, error) {
				switch change {
				case "source bytes":
					write(t, root, "openlune/skills/review/references/guide.md", []byte("Changed during review."))
				case "source addition":
					write(t, root, "openlune/skills/review/new.txt", []byte("New during review."))
				case "source removal":
					if err := os.Remove(filepath.Join(root, "openlune/skills/review/assets/data.bin")); err != nil {
						t.Fatal(err)
					}
				case "source execute", "native execute":
					path := "openlune/skills/review/scripts/check.sh"
					if change == "native execute" {
						path = ".github/skills/review-workflow/scripts/check.sh"
					}

					if err := os.Chmod(filepath.Join(root, path), 0644); err != nil {
						t.Fatal(err)
					}
				case "cancel":
					cancel()
				case "decline":
					return false, nil
				}

				return true, nil
			}

			result, err := service.Apply(operationContext, req)
			if err == nil || result.Changed != 0 || change == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatalf("changed review was published: %#v, %v", result, err)
			}

			if change == "native execute" {
				// Preserve the contributor's mode edit, then compare all other output.
				if err := os.Chmod(filepath.Join(root, ".github/skills/review-workflow/scripts/check.sh"), 0755); err != nil {
					t.Fatal(err)
				}
			}

			if !reflect.DeepEqual(before, skillOutputSnapshot(t, root)) {
				t.Fatal("review failure wrote configuration")
			}
		})
	}
}

func TestSkillDestinationConflictsProtectFiles(t *testing.T) {
	for _, conflict := range []string{"unmanaged identical", "unmanaged supporting file", "symlink parent", "edited bytes", "execute drift", "missing owned"} {
		t.Run(conflict, func(t *testing.T) {
			if conflict == "execute drift" {
				requirePOSIXFixture(t, "requires POSIX permission bits")
			}

			root := skillFixture(t)
			planner := planner(t)
			service := application.Service{Planner: planner}
			native := ".github/skills/review-workflow/SKILL.md"

			switch conflict {
			case "unmanaged identical":
				write(t, root, native, read(t, root, "openlune/skills/review/SKILL.md"))
			case "unmanaged supporting file":
				write(t, root, ".github/skills/review-workflow/assets/data.bin", []byte("User asset."))
			case "symlink parent":
				if err := os.MkdirAll(filepath.Join(root, ".github"), 0700); err != nil {
					t.Fatal(err)
				}

				symlinkOrSkip(t, t.TempDir(), filepath.Join(root, ".github/skills"))
			default:
				if _, err := service.Apply(ctx, request(root, client.Copilot)); err != nil {
					t.Fatal(err)
				}

				switch conflict {
				case "edited bytes":
					write(t, root, native, []byte("Local edit."))
				case "execute drift":
					if err := os.Chmod(filepath.Join(root, native), 0744); err != nil {
						t.Fatal(err)
					}
				case "missing owned":
					if err := os.Remove(filepath.Join(root, native)); err != nil {
						t.Fatal(err)
					}
				}
			}

			// The symlink case is checked by the rooted writer before any read.
			if _, err := service.Apply(ctx, request(root, client.Copilot)); err == nil {
				t.Fatal("unsafe skill destination was published")
			}
		})
	}
}

func TestSharedSkillFilesRequireContentAndExecuteAgreement(t *testing.T) {
	requirePOSIXFixture(t, "requires POSIX execute-bit preservation")

	root := t.TempDir()
	write(t, root, "openlune/manifest.yaml", []byte("version: '0.1'\nskills:\n  workflow: {source: first}\n"))
	write(t, root, "openlune/other.yaml", []byte("version: '0.1'\nskills:\n  workflow: {source: second}\n"))

	for _, directory := range []string{"first", "second"} {
		write(t, root, "openlune/"+directory+"/SKILL.md", []byte("---\nname: review\ndescription: Review changes.\n---\n"))
		write(t, root, "openlune/"+directory+"/check.sh", []byte("#!/bin/sh\nexit 99\n"))

		if err := os.Chmod(filepath.Join(root, "openlune", directory, "check.sh"), 0755); err != nil {
			t.Fatal(err)
		}
	}

	registry, err := adapter.NewRegistry(
		sharedSkillAdapter{clientID: client.Copilot},
		sharedSkillAdapter{clientID: client.ClaudeCode},
	)
	if err != nil {
		t.Fatal(err)
	}

	planner := planner(t)
	planner.Registry = registry
	service := application.Service{Planner: planner}
	first := request(root, client.Copilot)
	second := request(root, client.ClaudeCode)
	second.ManifestPath = "openlune/other.yaml"

	if _, err := service.Apply(ctx, first); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(filepath.Join(root, "openlune/second/check.sh"), 0644); err != nil {
		t.Fatal(err)
	}

	before := skillOutputSnapshot(t, root)
	if _, err := service.Apply(ctx, second); err == nil || !strings.Contains(err.Error(), "shared output conflict") || !reflect.DeepEqual(before, skillOutputSnapshot(t, root)) {
		t.Fatalf("execute mismatch was shared: %v", err)
	}

	if err := os.Chmod(filepath.Join(root, "openlune/second/check.sh"), 0755); err != nil {
		t.Fatal(err)
	}

	write(t, root, "openlune/second/check.sh", []byte("Different bytes."))
	if _, err := service.Apply(ctx, second); err == nil || !strings.Contains(err.Error(), "shared output conflict") {
		t.Fatalf("content mismatch was shared: %v", err)
	}

	write(t, root, "openlune/second/check.sh", read(t, root, "openlune/first/check.sh"))
	result, err := service.Apply(ctx, second)
	if err != nil || result.Changed != 0 || !result.OwnershipChanged {
		t.Fatalf("matching outputs did not add a zero-write claim: %#v, %v", result, err)
	}

	if err := os.Chmod(filepath.Join(root, "openlune/first/check.sh"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Apply(ctx, first); err == nil || !strings.Contains(err.Error(), "shared output conflict") {
		t.Fatalf("one client changed shared execute intent: %v", err)
	}

	if err := os.Chmod(filepath.Join(root, "openlune/second/check.sh"), 0644); err != nil {
		t.Fatal(err)
	}

	result, err = service.Apply(ctx, first)
	if err != nil || result.Changed != 1 {
		t.Fatalf("aligned execute intent did not update shared output: %#v, %v", result, err)
	}

	shared := plan(t, planner, root, client.Copilot)
	for _, record := range shared.NextOwnership.Records {
		if len(record.Claims) != 2 || record.Executable == nil {
			t.Fatalf("shared skill claim lost its executable requirement: %#v", record)
		}
	}

	write(t, root, "openlune/manifest.yaml", []byte("version: '0.1'\ninstructions: {source: instructions.md}\n"))
	write(t, root, "openlune/instructions.md", []byte("Guidance."))
	if _, err := service.Apply(ctx, first); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(filepath.Join(root, "openlune/second/check.sh"), 0755); err != nil {
		t.Fatal(err)
	}

	if _, err := service.Apply(ctx, second); err == nil || !strings.Contains(err.Error(), "shared output conflict") {
		t.Fatalf("retained claim authorized new execute intent: %v", err)
	}
}

func skillOutputSnapshot(t *testing.T, root string) map[string]initializationFileSnapshot {
	t.Helper()
	files := treeSnapshot(t, root)

	for name := range files {
		relative, err := filepath.Rel(root, name)
		if err != nil {
			t.Fatal(err)
		}

		if strings.HasPrefix(filepath.ToSlash(relative), "openlune/") {
			delete(files, name)
		}
	}

	return files
}

// This test adapter uses a shared native directory to exercise agreement without
// changing the production clients' distinct output locations.
type sharedSkillAdapter struct {
	copilot.Adapter
	clientID client.ID
}

func (a sharedSkillAdapter) Definition() adapter.Definition {
	definition := a.Adapter.Definition()
	definition.Client = a.clientID

	return definition
}

func (a sharedSkillAdapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	compilation, err := a.Adapter.Compile(setup)
	compilation.Client = a.Definition().Client

	return compilation, err
}

func TestSkillSourceOutputSeparation(t *testing.T) {
	for _, clientID := range []client.ID{client.Copilot, client.ClaudeCode} {
		for _, layout := range []string{"repository root", "separate directory", "root manifest separate source"} {
			t.Run(string(clientID)+"/"+layout, func(t *testing.T) {
				root := t.TempDir()
				manifestPath := "manifest.yaml"
				source := "."
				isolated := layout != "repository root"
				expectedFiles := 2
				if layout == "separate directory" {
					manifestPath = "inputs/manifest.yaml"
				}

				if layout == "root manifest separate source" {
					source = "skills/review"
					expectedFiles = 1
				}

				write(t, root, manifestPath, []byte("version: '0.1'\nskills:\n  review: {source: "+source+"}\n"))
				write(t, root, filepath.ToSlash(filepath.Join(filepath.Dir(manifestPath), source, "SKILL.md")), []byte("---\nname: review\ndescription: Review changes.\n---\nReview carefully.\n"))
				planner := planner(t)
				service := application.Service{Planner: planner}
				verifier := verification.Service{Planner: planner}
				applyRequest := request(root, clientID)
				applyRequest.ManifestPath = manifestPath
				before := treeSnapshot(t, root)

				for attempt := 0; attempt < 2; attempt++ {
					result, err := service.Apply(ctx, applyRequest)
					if isolated {
						if err != nil || attempt == 0 && result.Changed != expectedFiles || attempt == 1 && (result.Changed != 0 || result.OwnershipChanged) {
							t.Fatalf("apply %d: %#v, %v", attempt, result, err)
						}
					} else if err == nil || !strings.Contains(err.Error(), "skill review: source") || !strings.Contains(err.Error(), "contains generated output") {
						t.Fatalf("apply %d must reject overlapping source: %v", attempt, err)
					}

					verified, err := verifier.Verify(ctx, verification.Request{
						RepositoryRoot: root,
						ManifestPath:   manifestPath,
						Client:         clientID,
					})
					if isolated {
						if err != nil || len(verified.Findings) != 0 {
							t.Fatalf("verify %d: %#v, %v", attempt, verified, err)
						}
					} else if err == nil || !strings.Contains(err.Error(), "contains generated output") {
						t.Fatalf("verify %d must reject overlapping source: %v", attempt, err)
					}

					after := treeSnapshot(t, root)
					if (!isolated || attempt == 1) && !sameSnapshot(before, after) {
						t.Fatal("rejected or unchanged workflow wrote files")
					}

					before = after
				}
			})
		}
	}
}

func TestSkillOutputSeparationResolvesManifestDirectoryAlias(t *testing.T) {
	for _, clientID := range []client.ID{client.Copilot, client.ClaudeCode} {
		for _, isolated := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/isolated=%t", clientID, isolated), func(t *testing.T) {
				root := t.TempDir()
				directory := filepath.Dir(skillDirectory(clientID))
				if isolated {
					directory = "inputs"
				}

				write(t, root, directory+"/manifest.yaml", []byte("version: '0.1'\nskills:\n  review: {source: .}\n"))
				write(t, root, directory+"/SKILL.md", []byte("---\nname: review\ndescription: Review changes.\n---\nReview.\n"))
				symlinkOrSkip(t, directory, filepath.Join(root, "alias"))

				_, err := planner(t).Plan(ctx, planning.Request{
					RepositoryRoot: root,
					ManifestPath:   "alias/manifest.yaml",
					Client:         clientID,
				})
				if isolated && err != nil {
					t.Fatalf("isolated alias: %v", err)
				}

				if !isolated && (err == nil || !strings.Contains(err.Error(), "contains generated output")) {
					t.Fatalf("overlapping canonical source was accepted: %v", err)
				}
			})
		}
	}
}
