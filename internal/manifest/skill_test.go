package manifest_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/spec"
)

const skillManifest = `version: "0.1"
skills:
  review-workflow:
    source: skills/review
`

const skillDocument = `---
name: review-changes
description: Review changes when asked for a code review.
license: MIT
compatibility: Requires Git.
allowed-tools: Bash(git:*) Read
metadata:
  author: OpenLune contributors
  version: "1"
---
# Review changes

Read [guidance](references/guide.md) and run scripts/check.sh when needed.
$ARGUMENTS ${CLAUDE_SKILL_DIR} {{literal}} $(touch marker)
!` + "`touch marker`\n"

func skillRepository(t *testing.T) string {
	t.Helper()
	root := repository(t, skillManifest)
	write(t, root, "openlune/skills/review/SKILL.md", skillDocument)

	return root
}

func TestSkillSourcesAndIndependentResolution(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture requires POSIX execute bits")
	}

	root := skillRepository(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	write(t, root, "openlune/skills/review/references/guide.md", "\xff\x00binary supporting Markdown\n")
	write(t, root, "openlune/skills/review/assets/data.bin", "\x00\xff\xfe")
	write(t, root, "openlune/skills/review/.hidden", "")
	write(t, root, "openlune/skills/review/scripts/check.sh", "#!/bin/sh\ntouch marker\n")

	if err := os.Chmod(filepath.Join(root, "openlune/skills/review/scripts/check.sh"), 0751); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(root, "openlune/skills/review/empty"), 0700); err != nil {
		t.Fatal(err)
	}

	// A second skill can share its ID with another resource kind. Neither its
	// native name nor its source directory is inferred from that ID.
	write(t, root, manifest.DefaultPath, skillManifest+`  inherited-tools:
    source: ./skills//other
agents:
  review-workflow:
    description: Review agent.
    instructions: agents/reviewer.md
`)
	otherDocument := "---\r\nname: 'Other: Review_2.0'\r\ndescription: 123\r\n---\r\n"
	write(t, root, "openlune/skills/other/SKILL.md", otherDocument)
	beforeRoot, beforeHome := snapshot(t, root), snapshot(t, home)
	document := load(t, root, "")

	for _, clientID := range []client.ID{client.Copilot, client.ClaudeCode} {
		setup, err := document.Resolve(clientID)
		if err != nil {
			t.Fatal(err)
		}

		skill := setup.Skills["review-workflow"]

		if len(setup.Skills) != 2 || skill.Source.Path != "skills/review" || skill.Metadata.Name != "review-changes" || skill.Metadata.Description != "Review changes when asked for a code review." || *skill.Metadata.License != "MIT" || *skill.Metadata.Compatibility != "Requires Git." || *skill.Metadata.AllowedTools != "Bash(git:*) Read" || skill.Metadata.Metadata["version"] != "1" {
			t.Fatalf("skill metadata = %#v", skill)
		}

		wantPaths := []string{".hidden", "SKILL.md", "assets/data.bin", "references/guide.md", "scripts/check.sh"}
		var gotPaths []string

		for _, file := range skill.Source.Files {
			gotPaths = append(gotPaths, file.Path)
			content, err := os.ReadFile(filepath.Join(root, "openlune/skills/review", file.Path))
			if err != nil || string(content) != string(file.Content) || file.Executable != (file.Path == "scripts/check.sh") {
				t.Fatalf("file snapshot = %#v, error = %v", file, err)
			}
		}

		if !slices.Equal(gotPaths, wantPaths) {
			t.Fatalf("paths = %v, want %v", gotPaths, wantPaths)
		}

		other := setup.Skills["inherited-tools"]

		if other.Source.Path != "skills/other" || other.Metadata.Name != "Other: Review_2.0" || other.Metadata.Description != "123" || other.Metadata.License != nil || other.Metadata.Compatibility != nil || other.Metadata.AllowedTools != nil || other.Metadata.Metadata != nil || string(other.Source.Files[0].Content) != otherDocument {
			t.Fatalf("optional metadata or literal bytes changed: %#v", other)
		}

		// Mutate every owned collection, pointer and nested byte slice.
		*skill.Metadata.License = "changed"
		*skill.Metadata.Compatibility = "changed"
		*skill.Metadata.AllowedTools = "changed"
		skill.Metadata.Metadata["version"] = "changed"
		skill.Source.Files[1].Content[0] = '!'
		skill.Source.Files[0].Path = "changed"
		skill.Source.Files[4].Executable = false
		setup.Skills["review-workflow"] = spec.Skill{}
		delete(setup.Skills, "inherited-tools")
		fresh, err := document.Resolve(clientID)
		if err != nil {
			t.Fatal(err)
		}

		original := fresh.Skills["review-workflow"]

		if len(fresh.Skills) != 2 || *original.Metadata.License != "MIT" || *original.Metadata.Compatibility != "Requires Git." || *original.Metadata.AllowedTools != "Bash(git:*) Read" || original.Metadata.Metadata["version"] != "1" || original.Source.Files[0].Path != ".hidden" || string(original.Source.Files[1].Content) != skillDocument || !original.Source.Files[4].Executable {
			t.Fatalf("resolution aliases mutable skill data: %#v", original)
		}
	}

	if !reflect.DeepEqual(beforeRoot, snapshot(t, root)) || !reflect.DeepEqual(beforeHome, snapshot(t, home)) {
		t.Fatal("loading/resolution wrote files or executed skill content")
	}
}

func TestSkillOnlyManifestAndSnapshotChanges(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture requires POSIX execute bits")
	}

	root := skillRepository(t)
	document := load(t, root, "")
	original, err := document.Resolve(client.Copilot)
	if err != nil || len(original.Skills) != 1 || len(original.Agents) != 0 || len(original.MCP) != 0 || original.Instructions != nil {
		t.Fatalf("skill-only setup = %#v, error = %v", original, err)
	}

	write(t, root, "openlune/skills/review/new.bin", "\x00new")
	write(t, root, "openlune/skills/review/SKILL.md", strings.ReplaceAll(skillDocument, "# Review changes", "# Changed"))
	fresh := load(t, root, "")
	changed, err := fresh.Resolve(client.Copilot)
	if err != nil || reflect.DeepEqual(original.Skills, changed.Skills) || len(changed.Skills["review-workflow"].Source.Files) != 2 {
		t.Fatalf("source changes were lost: %#v, %v", changed, err)
	}

	if err := os.Chmod(filepath.Join(root, "openlune/skills/review/new.bin"), 0744); err != nil {
		t.Fatal(err)
	}

	fresh = load(t, root, "")
	executable, err := fresh.Resolve(client.Copilot)
	if err != nil || !executable.Skills["review-workflow"].Source.Files[1].Executable || reflect.DeepEqual(changed.Skills, executable.Skills) {
		t.Fatalf("execute-bit change was lost: %#v, %v", executable, err)
	}

	stillOriginal, err := document.Resolve(client.ClaudeCode)
	if err != nil || !reflect.DeepEqual(original.Skills, stillOriginal.Skills) {
		t.Fatal("resolved snapshot reread changed source files")
	}
}

func TestSkillSourceCanSelectManifestDirectory(t *testing.T) {
	for _, source := range []string{".", "./", ".//."} {
		t.Run(source, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, manifest.DefaultPath, "version: '0.1'\nskills:\n  review: {source: '"+source+"'}\n")
			write(t, root, "openlune/SKILL.md", skillDocument)
			write(t, root, "openlune/data.bin", "\x00\xff")
			document := load(t, root, "")
			setup, err := document.Resolve(client.Copilot)
			if err != nil {
				t.Fatal(err)
			}

			skill := setup.Skills["review"]
			var paths []string

			for _, file := range skill.Source.Files {
				paths = append(paths, file.Path)
			}

			if skill.Source.Path != "." || !slices.Equal(paths, []string{"SKILL.md", "data.bin", "manifest.yaml"}) {
				t.Fatalf("manifest-directory source = %#v", skill.Source)
			}
		})
	}
}

func TestSkillDeclarationValidation(t *testing.T) {
	for name, content := range map[string]string{
		"missing source":       "skills:\n  review: {}\n",
		"invalid ID":           "skills:\n  bad/id: {source: skills/review}\n",
		"parent source":        "skills:\n  review: {source: ../review}\n",
		"absolute source":      "skills:\n  review: {source: /review}\n",
		"empty source":         "skills:\n  review: {source: ''}\n",
		"null declaration":     "skills:\n  review: null\n",
		"manifest name":        "skills:\n  review: {source: skills/review, name: other}\n",
		"manifest description": "skills:\n  review: {source: skills/review, description: Other}\n",
		"client settings":      "skills:\n  review: {source: skills/review, clients: {claude-code: {}}}\n",
		"duplicate resource":   "skills:\n  review: {source: skills/review}\n  review: {source: skills/review}\n",
		"duplicate name":       "skills:\n  first: {source: skills/review}\n  second: {source: skills/review}\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := skillRepository(t)
			write(t, root, manifest.DefaultPath, "version: '0.1'\n"+content)
			assertSkillLoadError(t, root, "")
		})
	}
}

func TestSkillMetadataValidation(t *testing.T) {
	for name, content := range map[string]string{
		"no frontmatter":      "# Review changes\n",
		"BOM before header":   "\ufeff" + skillDocument,
		"leading blank":       "\n" + skillDocument,
		"unterminated":        "---\nname: review\n",
		"blank":               "---\n---\n",
		"invalid UTF8":        skillDocument + "\xff",
		"NUL":                 skillDocument + "\x00",
		"sequence":            "---\n- review\n---\n",
		"malformed":           "---\nname: [\n---\n",
		"duplicate key":       strings.Replace(skillDocument, "name: review-changes", "name: review-changes\nname: duplicate", 1),
		"missing name":        strings.Replace(skillDocument, "name: review-changes\n", "", 1),
		"missing description": strings.Replace(skillDocument, "description: Review changes when asked for a code review.\n", "", 1),
		"null name":           strings.Replace(skillDocument, "name: review-changes", "name: null", 1),
		"blank name":          strings.Replace(skillDocument, "name: review-changes", "name: ' '", 1),
		"NUL name":            strings.Replace(skillDocument, "name: review-changes", `name: "bad\0name"`, 1),
		"blank description":   "---\nname: review\ndescription: ' '\n---\n",
		"NUL description":     "---\nname: review\ndescription: \"bad\\0text\"\n---\n",
		"NUL license":         strings.Replace(skillDocument, "license: MIT", `license: "bad\0text"`, 1),
		"list description":    "---\nname: review\ndescription: [review]\n---\n",
		"nested metadata":     strings.Replace(skillDocument, "author: OpenLune contributors", "author: {nested: value}", 1),
		"NUL metadata":        strings.Replace(skillDocument, "author: OpenLune contributors", `author: "bad\0text"`, 1),
		"unknown field":       strings.Replace(skillDocument, "license: MIT", "unexpected: value", 1),
		"NUL allowed-tools":   strings.Replace(skillDocument, "allowed-tools: Bash(git:*) Read", `allowed-tools: "bad\0text"`, 1),
		"client behavior gap": strings.Replace(skillDocument, "license: MIT", "disable-model-invocation: true", 1),
		"trailing YAML":       "---\nname: review\ndescription: Review\n...\nname: ignored\n---\n",
	} {
		t.Run(name, func(t *testing.T) {
			root := skillRepository(t)
			write(t, root, "openlune/skills/review/SKILL.md", content)
			assertSkillLoadError(t, root, "SKILL.md")
		})
	}
}

func TestSkillAllowedToolsListNamesExpectedForm(t *testing.T) {
	for _, value := range []string{"[Read, Grep]", "[]", "\n  - Read", "{Read: true}"} {
		t.Run(value, func(t *testing.T) {
			root := skillRepository(t)
			write(t, root, "openlune/skills/review/SKILL.md", "---\nname: review\ndescription: Review\nallowed-tools: "+value+"\n---\n")
			assertSkillLoadError(t, root, "allowed-tools: expected one space-separated string")
		})
	}
}

func TestSkillTreeContainment(t *testing.T) {
	for _, scenario := range []string{
		"file alias", "directory aliases", "source alias", "manifest directory alias", "SKILL alias",
		"source outside manifest", "source absolute link", "source missing", "source is file",
		"file outside skill", "directory outside skill", "absolute link", "dangling link", "link loop", "directory cycle",
		"missing SKILL", "directory SKILL", "unsafe supporting path",
	} {
		t.Run(scenario, func(t *testing.T) {
			root := skillRepository(t)
			skillRoot := filepath.Join(root, "openlune/skills/review")
			write(t, root, "openlune/skills/review/assets/data.bin", "\x00\xff")
			write(t, root, "openlune/sibling.md", "Outside the skill but inside the manifest directory.\n")
			valid := false
			manifestPath := ""

			switch scenario {
			case "file alias":
				link(t, "assets/data.bin", filepath.Join(skillRoot, "copy.bin"))
				valid = true
			case "directory aliases":
				link(t, "assets", filepath.Join(skillRoot, "copy-one"))
				link(t, "assets", filepath.Join(skillRoot, "copy-two"))
				valid = true
			case "source alias":
				link(t, "review", filepath.Join(root, "openlune/skills/alias"))
				write(t, root, manifest.DefaultPath, strings.ReplaceAll(skillManifest, "skills/review", "skills/alias"))
				valid = true
			case "manifest directory alias":
				link(t, "openlune", filepath.Join(root, "alias"))
				manifestPath = "alias/manifest.yaml"
				valid = true
			case "SKILL alias":
				if err := os.Rename(filepath.Join(skillRoot, "SKILL.md"), filepath.Join(skillRoot, "body.md")); err != nil {
					t.Fatal(err)
				}

				link(t, "body.md", filepath.Join(skillRoot, "SKILL.md"))
				valid = true
			case "source outside manifest":
				link(t, "../../..", filepath.Join(root, "openlune/skills/escape"))
				write(t, root, manifest.DefaultPath, strings.ReplaceAll(skillManifest, "skills/review", "skills/escape"))
			case "source absolute link":
				link(t, skillRoot, filepath.Join(root, "openlune/skills/alias"))
				write(t, root, manifest.DefaultPath, strings.ReplaceAll(skillManifest, "skills/review", "skills/alias"))
			case "source missing":
				write(t, root, manifest.DefaultPath, strings.ReplaceAll(skillManifest, "skills/review", "missing"))
			case "source is file":
				write(t, root, manifest.DefaultPath, strings.ReplaceAll(skillManifest, "skills/review", "sibling.md"))
			case "file outside skill":
				link(t, "../../sibling.md", filepath.Join(skillRoot, "escape.md"))
			case "directory outside skill":
				link(t, "..", filepath.Join(skillRoot, "escape"))
			case "absolute link":
				link(t, filepath.Join(skillRoot, "assets/data.bin"), filepath.Join(skillRoot, "absolute.bin"))
			case "dangling link":
				link(t, "missing", filepath.Join(skillRoot, "dangling"))
			case "link loop":
				link(t, "loop", filepath.Join(skillRoot, "loop"))
			case "directory cycle":
				link(t, ".", filepath.Join(skillRoot, "cycle"))
			case "missing SKILL":
				if err := os.Remove(filepath.Join(skillRoot, "SKILL.md")); err != nil {
					t.Fatal(err)
				}
			case "directory SKILL":
				if err := os.Remove(filepath.Join(skillRoot, "SKILL.md")); err != nil {
					t.Fatal(err)
				}

				if err := os.Mkdir(filepath.Join(skillRoot, "SKILL.md"), 0700); err != nil {
					t.Fatal(err)
				}
			case "unsafe supporting path":
				if runtime.GOOS == "windows" {
					t.Skip("Windows file names cannot contain a backslash")
				}

				write(t, root, "openlune/skills/review/back\\slash.bin", "data")
			}

			document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{
				RepositoryRoot: root,
				Path:           manifestPath,
			})

			if (err == nil) != valid {
				t.Fatalf("valid = %v, error = %v", valid, err)
			}

			if !valid {
				if !strings.Contains(err.Error(), "skills.review-workflow.source") || !reflect.DeepEqual(document, manifest.Manifest{}) {
					t.Fatalf("missing skill context or returned partial document: %#v, %v", document, err)
				}

				return
			}

			setup, err := document.Resolve(client.Copilot)
			if err != nil {
				t.Fatal(err)
			}

			for _, file := range setup.Skills["review-workflow"].Source.Files {
				if strings.Contains(file.Path, "copy") && string(file.Content) != "\x00\xff" {
					t.Fatalf("symlink was not materialized: %#v", file)
				}
			}
		})
	}
}

func assertSkillLoadError(t *testing.T, root, detail string) {
	t.Helper()
	document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})

	if err == nil || !strings.Contains(err.Error(), manifest.DefaultPath) || !strings.Contains(err.Error(), detail) {
		t.Fatalf("error = %v, want manifest path and %q", err, detail)
	}

	if !reflect.DeepEqual(document, manifest.Manifest{}) {
		t.Fatal("returned partial manifest")
	}
}

func TestSkillMetadataOptionalValues(t *testing.T) {
	for _, optional := range []string{"", "license: null\ncompatibility: null\nallowed-tools: null\nmetadata: null\n", "license: ''\ncompatibility: ''\nallowed-tools: ''\nmetadata: {}\n"} {
		t.Run(fmt.Sprintf("%q", optional), func(t *testing.T) {
			root := skillRepository(t)
			write(t, root, "openlune/skills/review/SKILL.md", "---\nname: review\ndescription: Review\n"+optional+"---")
			document := load(t, root, "")
			setup, err := document.Resolve(client.ClaudeCode)
			if err != nil {
				t.Fatal(err)
			}

			metadata := setup.Skills["review-workflow"].Metadata
			explicit := strings.Contains(optional, "{}")

			if (metadata.License != nil) != explicit || (metadata.Compatibility != nil) != explicit || (metadata.AllowedTools != nil) != explicit || (metadata.Metadata != nil) != explicit {
				t.Fatalf("optional values lost omission/empty distinction: %#v", metadata)
			}
		})
	}
}
