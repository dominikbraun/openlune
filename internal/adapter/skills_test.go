package adapter_test

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/adapter/copilotcli"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestSkillCompilationPreservesLoadedFiles(t *testing.T) {
	for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		clientID := implementation.Definition().Identity.Client
		t.Run(string(clientID), func(t *testing.T) {
			root, home := t.TempDir(), t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("OPENLUNE_SKILL_MARKER", filepath.Join(root, "script-ran"))

			if err := os.CopyFS(root, os.DirFS("testdata/skills/source")); err != nil {
				t.Fatal(err)
			}

			document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if err != nil {
				t.Fatal(err)
			}

			setup, err := document.Resolve(clientID)
			if err != nil {
				t.Fatal(err)
			}

			original, _ := document.Resolve(clientID)

			// Compilation must use loaded bytes even after sources disappear.
			if err := os.RemoveAll(filepath.Join(root, "openlune/skills")); err != nil {
				t.Fatal(err)
			}

			beforeRoot, beforeHome := skillSnapshot(t, root), skillSnapshot(t, home)
			compilation, err := implementation.Compile(setup)
			if err != nil {
				t.Fatal(err)
			}

			if len(compilation.Files) != 5 || len(compilation.Skills) != 2 || compilation.Identity != implementation.Definition().Identity {
				t.Fatalf("incomplete skill compilation: %#v", compilation)
			}

			directory := ".github/skills"
			if clientID == client.ClaudeCode {
				directory = ".claude/skills"
			}

			expectedFiles := make(map[string]spec.SkillFile)
			for id, skill := range original.Skills {
				for _, source := range skill.Source.Files {
					expectedFiles[directory+"/"+id+"/"+source.Path] = source
				}
			}

			var outputPaths []string
			for _, file := range compilation.Files {
				outputPaths = append(outputPaths, file.Path)
				expected, found := expectedFiles[file.Path]
				if !found || !bytes.Equal(expected.Content, file.Content) || !implementation.AllowsNativePath(file.Path) || file.Resource.Kind != spec.SkillKind || file.Executable == nil || *file.Executable != expected.Executable {
					t.Fatalf("skill file or execute intent changed: %#v", file)
				}
				delete(expectedFiles, file.Path)
			}

			if len(expectedFiles) != 0 {
				t.Fatalf("skill files missing from output: %v", expectedFiles)
			}

			if !slices.IsSorted(outputPaths) || !reflect.DeepEqual(setup, original) {
				t.Fatal("compilation is unordered or mutated its input")
			}

			review := compilation.Skills["review-workflow"]
			if review.Source != "skills/review" || review.Metadata.Name != "Review Changes" || len(review.Files) != 4 || review.Files[3].Source != "skills/review/scripts/check.sh" || !review.Files[3].Executable || !strings.Contains(strings.Join(review.Disclosures, " "), "session") {
				t.Fatalf("missing skill review information: %#v", review)
			}

			names := []string{"Review Changes"}
			if clientID == client.ClaudeCode {
				names = append(names, "review-workflow")
			}

			if !slices.Equal(review.InvocationNames, names) {
				t.Fatalf("invocation names = %v", review.InvocationNames)
			}

			for id, skill := range setup.Skills {
				slices.Reverse(skill.Source.Files)
				setup.Skills[id] = skill
			}

			repeated, err := implementation.Compile(setup)
			if err != nil || !reflect.DeepEqual(compilation, repeated) {
				t.Fatalf("source order changed compilation: %v", err)
			}

			compilation.Files[0].Content[0] = '!'
			*compilation.Files[0].Executable = !*compilation.Files[0].Executable
			*review.Metadata.License = "changed"
			*review.Metadata.Compatibility = "changed"
			review.Metadata.Metadata["author"] = "changed"
			review.Files[0].Source = "changed"
			review.InvocationNames[0] = "changed"
			review.Disclosures[0] = "changed"
			delete(compilation.Skills, "release-workflow")
			fresh, err := implementation.Compile(setup)
			if err != nil || !reflect.DeepEqual(fresh, repeated) {
				t.Fatalf("compilation aliases mutable source data: %v", err)
			}

			if !reflect.DeepEqual(beforeRoot, skillSnapshot(t, root)) || !reflect.DeepEqual(beforeHome, skillSnapshot(t, home)) {
				t.Fatal("compilation wrote files or executed skill content")
			}

		})
	}
}

func TestSkillNativeNamesFollowClientInterfaces(t *testing.T) {
	for _, test := range []struct {
		name    string
		copilot bool
		claude  bool
	}{
		{
			name:    "Review Changes_2.0:files",
			copilot: true,
			claude:  true,
		},
		{
			name:    strings.Repeat("界", 64),
			copilot: true,
			claude:  true,
		},
		{
			name:   strings.Repeat("a", 65),
			claude: true,
		},
		{
			name:   "-review",
			claude: true,
		},
		{
			name:   "review/files",
			claude: true,
		},
		{
			name:    "review  files",
			copilot: true,
		},
		{name: "bad\u200bname"},
		{name: "bad\u202ename"},
		{name: "bad\ue000name"},
		{name: "bad\u0378name"},
		{name: "bad\tname"},
		{name: "bad\u00a0name"},
		{name: "bad<name>"},
		{
			name:    "anthropic-skills:review",
			copilot: true,
		},
	} {
		for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
			id := implementation.Definition().Identity.Client
			t.Run(string(id)+"/"+test.name, func(t *testing.T) {
				skill := renderedSkill(t, spec.SkillMetadata{
					Name:        test.name,
					Description: "Review changes.",
				})
				compiled, err := implementation.Compile(spec.Setup{Skills: map[string]spec.Skill{"stable-id": skill}})
				valid := test.copilot
				if id == client.ClaudeCode {
					valid = test.claude
				}

				if (err == nil) != valid {
					t.Fatalf("valid = %v, error = %v", valid, err)
				}

				if valid && (compiled.Skills["stable-id"].Metadata.Name != test.name || !strings.Contains(compiled.Files[0].Path, "/stable-id/SKILL.md")) {
					t.Fatal("native name changed ownership path or metadata")
				}
			})
		}
	}
}

func TestSkillAdapterLimitsPreserveOtherClientsChoices(t *testing.T) {
	for _, test := range []struct {
		name    string
		id      string
		change  func(*spec.Skill)
		copilot bool
		claude  bool
	}{
		{
			name:    "description 1024",
			change:  func(skill *spec.Skill) { skill.Metadata.Description = strings.Repeat("界", 1024) },
			copilot: true,
			claude:  true,
		},
		{
			name:   "description 1537",
			change: func(skill *spec.Skill) { skill.Metadata.Description = strings.Repeat("a", 1537) },
			claude: true,
		},
		{
			name: "compatibility 501",
			change: func(skill *spec.Skill) {
				value := strings.Repeat("a", 501)
				skill.Metadata.Compatibility = &value
			},
			copilot: true,
		},
		{
			name:    "reserved directory",
			id:      "synced",
			copilot: true,
		},
		{
			name:    "reserved namespace directory",
			id:      "anthropic-skills",
			copilot: true,
		},
		{
			name: "skill-directory plugin gap",
			change: func(skill *spec.Skill) {
				skill.Source.Files = append(skill.Source.Files, spec.SkillFile{
					Path:    ".claude-plugin/plugin.json",
					Content: []byte(`{"name":"plugin"}`),
				})
			},
			copilot: true,
		},
	} {
		for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
			clientID := implementation.Definition().Identity.Client
			t.Run(string(clientID)+"/"+test.name, func(t *testing.T) {
				skill := renderedSkill(t, spec.SkillMetadata{
					Name:        "review",
					Description: "Review changes.",
				})

				if test.change != nil {
					test.change(&skill)
				}

				id := test.id
				if id == "" {
					id = "workflow"
				}

				compilation, err := implementation.Compile(spec.Setup{Skills: map[string]spec.Skill{id: skill}})
				valid := test.copilot
				if clientID == client.ClaudeCode {
					valid = test.claude
				}

				if (err == nil) != valid {
					t.Fatalf("valid = %v, error = %v", valid, err)
				}

				if valid && test.name == "description 1537" && !strings.Contains(strings.Join(compilation.Skills[id].Disclosures, " "), "truncates") {
					t.Fatal("missing native truncation disclosure")
				}
			})
		}
	}
}

func TestSkillOutputAndInvocationCollisions(t *testing.T) {
	for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		t.Run(string(implementation.Definition().Identity.Client), func(t *testing.T) {
			for _, paths := range [][]string{
				{"SKILL.md", "SKILL.md"},
				{"SKILL.md", "assets", "assets/icon.bin"},
				{"SKILL.md", "../escape"},
				{"SKILL.md", "a/../escape"},
				{"SKILL.md", "bad\\path"},
				{"SKILL.md", "/absolute"},
				{"supporting-only.md"},
			} {
				skill := renderedSkill(t, spec.SkillMetadata{
					Name:        "review",
					Description: "Review.",
				})
				skill.Source.Files = nil

				for _, name := range paths {
					skill.Source.Files = append(skill.Source.Files, spec.SkillFile{Path: name})
				}

				if result, err := implementation.Compile(spec.Setup{Skills: map[string]spec.Skill{"review": skill}}); err == nil || len(result.Files) != 0 {
					t.Fatalf("invalid file tree returned partial output: %v, %v", paths, err)
				}
			}

			for _, id := range []string{"../escape", "bad_id", strings.Repeat("a", 65)} {
				skill := renderedSkill(t, spec.SkillMetadata{
					Name:        "review",
					Description: "Review.",
				})

				if _, err := implementation.Compile(spec.Setup{Skills: map[string]spec.Skill{id: skill}}); err == nil {
					t.Fatalf("accepted invalid resource ID %q", id)
				}
			}

			first := renderedSkill(t, spec.SkillMetadata{
				Name:        "second",
				Description: "First skill.",
			})
			second := renderedSkill(t, spec.SkillMetadata{
				Name:        "other-name",
				Description: "Second skill.",
			})
			setup := spec.Setup{Skills: map[string]spec.Skill{
				"first":  first,
				"second": second,
			}}
			_, err := implementation.Compile(setup)
			if (err != nil) != (implementation.Definition().Identity.Client == client.ClaudeCode) {
				t.Fatalf("directory alias collision handled incorrectly: %v", err)
			}

			setup.Skills["second"] = first
			if _, err := implementation.Compile(setup); err == nil {
				t.Fatal("accepted duplicate native skill names")
			}
		})
	}
}

func TestSkillNativePaths(t *testing.T) {
	for _, implementation := range []adapter.Adapter{copilotcli.Adapter{}, claudecode.Adapter{}} {
		directory := ".github/skills/"
		if implementation.Definition().Identity.Client == client.ClaudeCode {
			directory = ".claude/skills/"
		}

		for _, test := range []struct {
			path  string
			valid bool
		}{
			{
				path:  directory + "review/SKILL.md",
				valid: true,
			},
			{
				path:  directory + "review/assets/图像.bin",
				valid: true,
			},
			{path: directory + "review"},
			{path: directory + "bad_id/SKILL.md"},
			{path: directory + "review/../escape"},
			{path: directory + "review/assets\\escape"},
			{path: directory + "review/assets:escape"},
			{path: directory + "review//SKILL.md"},
			{path: directory + "review/./SKILL.md"},
			{path: "outside/SKILL.md"},
		} {
			if implementation.AllowsNativePath(test.path) != test.valid {
				t.Fatalf("%s path %q: valid = %v", implementation.Definition().Identity.Client, test.path, test.valid)
			}
		}
	}
}

func TestSkillLoaderErrorsRemainSeparateFromAdapterLimits(t *testing.T) {
	for _, test := range []struct {
		name      string
		header    string
		loadError bool
	}{
		{
			name:      "missing description",
			header:    "name: review\n",
			loadError: true,
		},
		{
			name:      "unimplemented tool setting",
			header:    "name: review\ndescription: Review\nallowed-tools: []\n",
			loadError: true,
		},
		{
			name:      "unimplemented invocation setting",
			header:    "name: review\ndescription: Review\nuser-invocable: false\n",
			loadError: true,
		},
		{
			name:   "Copilot name limitation",
			header: "name: review!\ndescription: Review\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()

			for name, content := range map[string]string{
				"manifest.yaml": "version: '0.1'\nskills:\n  workflow: {source: .}\n",
				"SKILL.md":      "---\n" + test.header + "---\nBody.\n",
			} {
				if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}

			document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{
				RepositoryRoot: root,
				Path:           "manifest.yaml",
			})
			if (err != nil) != test.loadError {
				t.Fatalf("loader error = %v, want error = %v", err, test.loadError)
			}

			if test.loadError {
				return
			}

			setup, err := document.Resolve(client.CopilotCLI)
			if err != nil {
				t.Fatal(err)
			}

			if _, err := (copilotcli.Adapter{}).Compile(setup); err == nil || !strings.Contains(err.Error(), "Copilot CLI") {
				t.Fatalf("missing adapter-specific limitation: %v", err)
			}

			if _, err := (claudecode.Adapter{}).Compile(setup); err != nil {
				t.Fatalf("Copilot limitation incorrectly restricted Claude: %v", err)
			}
		})
	}
}

func renderedSkill(t *testing.T, metadata spec.SkillMetadata) spec.Skill {
	t.Helper()
	content, err := yaml.Marshal(metadata)
	if err != nil {
		t.Fatal(err)
	}

	return spec.Skill{
		Metadata: metadata,
		Source: spec.SkillSource{
			Path: "skills/source",
			Files: []spec.SkillFile{{
				Path:    "SKILL.md",
				Content: append(append([]byte("---\n"), content...), []byte("---\nBody.\n")...),
			}},
		},
	}
}

func skillSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() {
			files[name] = "directory"
			return nil
		}

		content, err := os.ReadFile(name)
		files[name] = string(content)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}
