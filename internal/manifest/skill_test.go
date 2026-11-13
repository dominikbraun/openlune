package manifest_test

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/spec"
)

const skillOnly = "version: \"0.1\"\nskills:\n  review-id:\n    source: skills/source-folder\n"
const skillText = "---\nname: native-review\ndescription: Review changes.\n---\nUse $ARGUMENTS, @reference.md and !`touch marker` literally.\n"

func TestSkillSourceExample(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../examples/skill-sources")); err != nil {
		t.Fatal(err)
	}

	before := snapshot(t, root)
	document := load(t, root, "")

	for _, clientID := range []client.ID{client.CopilotCLI, client.ClaudeCode} {
		setup, err := document.Resolve(clientID)
		if err != nil {
			t.Fatal(err)
		}

		skill := setup.Skills["change-review"]
		if len(setup.Skills) != 1 || skill.Metadata.Name != "review-changes" || len(skill.Source.Files) != 2 || skill.Metadata.Properties["category"] != "review" {
			t.Fatalf("example did not resolve: %#v", setup)
		}
	}

	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Fatal("loading the example wrote files")
	}
}

func skillRepository(t *testing.T, content string) string {
	t.Helper()
	root := repository(t, skillOnly)
	write(t, root, "openlune/skills/source-folder/SKILL.md", content)

	return root
}

func TestSkillSnapshotAndIndependentResolution(t *testing.T) {
	root := skillRepository(t, strings.Replace(skillText, "---\nUse", "license: MIT\ncompatibility: Requires a shell.\nmetadata:\n  author: Example\n---\nUse", 1))
	write(t, root, "openlune/skills/source-folder/assets/image.bin", string([]byte{0, 0xff, 0xfe}))
	write(t, root, "openlune/skills/source-folder/empty", "")
	write(t, root, "openlune/skills/source-folder/.hidden", "Included without ignore rules.\n")
	write(t, root, "openlune/skills/source-folder/references/nested/guide.md", "\x00\xff")
	write(t, root, "openlune/skills/source-folder/scripts/run.sh", "#!/bin/sh\ntouch marker\n")

	if err := os.Chmod(filepath.Join(root, "openlune/skills/source-folder/scripts/run.sh"), 0710); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(root, "openlune/skills/source-folder/empty-directory"), 0700); err != nil {
		t.Fatal(err)
	}

	write(t, root, manifest.DefaultPath, skillOnly+"  other-id:\n    source: skills/second\n")
	write(t, root, "openlune/skills/second/SKILL.md", "---\nname: second\ndescription: Another skill.\nmetadata: {}\n---\n")
	t.Setenv("PATH", "")
	before := snapshot(t, root)
	document := load(t, root, "")
	setup, err := document.Resolve(client.CopilotCLI)
	if err != nil {
		t.Fatal(err)
	}

	skill := setup.Skills["review-id"]
	if len(setup.Skills) != 2 || skill.Metadata.Name != "native-review" || skill.Source.Path != "skills/source-folder" || skill.Metadata.Description != "Review changes." || *skill.Metadata.License != "MIT" || *skill.Metadata.Compatibility != "Requires a shell." || skill.Metadata.Properties["author"] != "Example" {
		t.Fatalf("skill metadata: %#v", setup.Skills)
	}

	paths := make([]string, 0, len(skill.Source.Files))

	for _, file := range skill.Source.Files {
		paths = append(paths, file.Path)
		source, err := os.ReadFile(filepath.Join(root, "openlune", skill.Source.Path, file.Path))
		if err != nil || !bytes.Equal(source, file.Content) {
			t.Fatalf("source %q was changed: %v", file.Path, err)
		}

		if file.Executable != (file.Path == "scripts/run.sh") {
			t.Fatalf("wrong execution flag for %q", file.Path)
		}
	}

	if !reflect.DeepEqual(paths, []string{".hidden", "SKILL.md", "assets/image.bin", "empty", "references/nested/guide.md", "scripts/run.sh"}) {
		t.Fatalf("snapshot paths: %v", paths)
	}

	second := setup.Skills["other-id"]
	if second.Metadata.Properties == nil || second.Metadata.License != nil || second.Metadata.Compatibility != nil {
		t.Fatal("lost omitted and explicitly empty metadata")
	}

	original, err := document.Resolve(client.ClaudeCode)
	if err != nil || !reflect.DeepEqual(original, setup) {
		t.Fatalf("client selection changed shared skill data: %v", err)
	}

	skill.Source.Files[0].Content[0] = '!'
	skill.Source.Files[1].Path = "changed"
	skill.Source.Files[1].Executable = true
	skill.Metadata.Properties["author"] = "changed"
	*skill.Metadata.License = "changed"
	*skill.Metadata.Compatibility = "changed"
	delete(setup.Skills, "other-id")
	setup.Skills["review-id"] = spec.Skill{}
	fresh, err := document.Resolve(client.ClaudeCode)
	if err != nil || !reflect.DeepEqual(fresh, original) {
		t.Fatalf("resolution aliases mutable data: %v", err)
	}

	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Fatal("loading or resolving wrote files or executed skill content")
	}
}

func TestSkillSnapshotsTrackSourceChanges(t *testing.T) {
	root := skillRepository(t, skillText)
	write(t, root, "openlune/skills/source-folder/helper", "old content")
	document := load(t, root, "")
	original, err := document.Resolve(client.CopilotCLI)
	if err != nil {
		t.Fatal(err)
	}

	write(t, root, "openlune/skills/source-folder/helper", "new content")
	write(t, root, "openlune/skills/source-folder/added", "new file")

	if err := os.Chmod(filepath.Join(root, "openlune/skills/source-folder/helper"), 0755); err != nil {
		t.Fatal(err)
	}

	updatedDocument := load(t, root, "")
	updated, err := updatedDocument.Resolve(client.CopilotCLI)
	if err != nil {
		t.Fatal(err)
	}

	files := updated.Skills["review-id"].Source.Files
	if len(files) != 3 || files[1].Path != "added" || files[2].Path != "helper" || string(files[2].Content) != "new content" || !files[2].Executable {
		t.Fatalf("new snapshot did not capture changes: %#v", files)
	}

	if err := os.Remove(filepath.Join(root, "openlune/skills/source-folder/helper")); err != nil {
		t.Fatal(err)
	}

	removedDocument := load(t, root, "")
	removed, err := removedDocument.Resolve(client.CopilotCLI)
	if err != nil || len(removed.Skills["review-id"].Source.Files) != 2 {
		t.Fatalf("new snapshot retained removed source: %v", err)
	}

	unchanged, err := document.Resolve(client.CopilotCLI)
	if err != nil || !reflect.DeepEqual(unchanged, original) {
		t.Fatalf("loaded snapshot changed with the filesystem: %v", err)
	}
}

func TestSkillMetadataValidation(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "missing frontmatter",
			content: "Prompt only",
			want:    "first line",
		},
		{
			name:    "BOM",
			content: "\ufeff" + skillText,
			want:    "first line",
		},
		{
			name:    "unclosed",
			content: "---\nname: review\n",
			want:    "closing ---",
		},
		{
			name:    "empty frontmatter",
			content: "---\n---\n",
			want:    "frontmatter",
		},
		{
			name:    "malformed",
			content: "---\nname: [\n---\n",
			want:    "decode frontmatter",
		},
		{
			name:    "non mapping",
			content: "---\n[]\n---\n",
			want:    "decode frontmatter",
		},
		{
			name:    "missing name",
			content: "---\ndescription: Review.\n---\n",
			want:    "name",
		},
		{
			name:    "blank name",
			content: strings.Replace(skillText, "native-review", "' '", 1),
			want:    "name",
		},
		{
			name:    "missing description",
			content: "---\nname: review\n---\n",
			want:    "description",
		},
		{
			name:    "null description",
			content: strings.Replace(skillText, "Review changes.", "null", 1),
			want:    "description",
		},
		{
			name:    "long description",
			content: strings.Replace(skillText, "Review changes.", strings.Repeat("é", 1025), 1),
			want:    "1024",
		},
		{
			name:    "duplicate field",
			content: strings.Replace(skillText, "name:", "name: first\nname:", 1),
			want:    "already defined",
		},
		{
			name:    "unknown field",
			content: strings.Replace(skillText, "name:", "unknown: true\nname:", 1),
			want:    "unknown",
		},
		{
			name:    "tool approvals",
			content: strings.Replace(skillText, "name:", "allowed-tools: Bash\nname:", 1),
			want:    "allowed-tools",
		},
		{
			name:    "client field",
			content: strings.Replace(skillText, "name:", "disable-model-invocation: true\nname:", 1),
			want:    "disable-model-invocation",
		},
		{
			name:    "invalid metadata",
			content: strings.Replace(skillText, "name:", "metadata: []\nname:", 1),
			want:    "cannot unmarshal",
		},
		{
			name:    "duplicate metadata",
			content: strings.Replace(skillText, "name:", "metadata: {key: a, key: b}\nname:", 1),
			want:    "already defined",
		},
		{
			name:    "empty compatibility",
			content: strings.Replace(skillText, "name:", "compatibility: ''\nname:", 1),
			want:    "compatibility",
		},
		{
			name:    "long compatibility",
			content: strings.Replace(skillText, "name:", "compatibility: "+strings.Repeat("é", 501)+"\nname:", 1),
			want:    "500",
		},
		{
			name:    "invalid UTF8",
			content: skillText + "\xff",
			want:    "UTF-8",
		},
		{
			name:    "NUL body",
			content: skillText + "\x00",
			want:    "NUL",
		},
		{
			name:    "escaped NUL",
			content: strings.Replace(skillText, "Review changes.", "\"text\\0\"", 1),
			want:    "NUL",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := skillRepository(t, test.content)
			assertSkillLoadError(t, root, test.want)
		})
	}
}

func TestSkillMetadataPreservesValidChoices(t *testing.T) {
	for _, content := range []string{
		skillText,
		strings.ReplaceAll(skillText, "\n", "\r\n"),
		strings.Replace(skillText, "Review changes.", strings.Repeat("é", 1024), 1),
		strings.Replace(skillText, "name:", "compatibility: "+strings.Repeat("é", 500)+"\nname:", 1),
		strings.Replace(skillText, "native-review", "9-review", 1),
		strings.Replace(skillText, "native-review", "Display 名", 1),
		strings.Replace(skillText, "name:", "license: ''\nmetadata: {version: '1.0'}\nname:", 1),
		"---\nname: metadata-only\ndescription: No body required.\n---",
	} {
		root := skillRepository(t, content)
		document := load(t, root, "")
		setup, err := document.Resolve(client.ClaudeCode)
		if err != nil || string(setup.Skills["review-id"].Source.Files[0].Content) != content {
			t.Fatalf("valid skill was rejected or changed: %v", err)
		}
	}
}

func assertSkillLoadError(t *testing.T, root, want string) {
	t.Helper()
	document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
	if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), manifest.DefaultPath) {
		t.Fatalf("error = %v, want %q with manifest path", err, want)
	}

	if !reflect.DeepEqual(document, manifest.Manifest{}) {
		t.Fatal("failed loading returned a partial manifest")
	}
}

func TestSkillDeclarations(t *testing.T) {
	for _, test := range []struct {
		declaration string
		want        string
	}{
		{
			declaration: "skills: {Bad: {source: skills/source-folder}}",
			want:        "resource ID",
		},
		{
			declaration: "skills: {review-id: {}}",
			want:        "source",
		},
		{
			declaration: "skills: {review-id: {source: ../outside}}",
			want:        "parent",
		},
		{
			declaration: "skills: {review-id: {source: /outside}}",
			want:        "relative path",
		},
		{
			declaration: "skills: {review-id: {source: skills/source-folder, name: override}}",
			want:        "name",
		},
		{
			declaration: "skills: {review-id: {source: skills/source-folder, clients: {}}}",
			want:        "clients",
		},
		{
			declaration: "skills: {one: {source: skills/source-folder}, two: {source: skills/source-folder}}",
			want:        "duplicate native name",
		},
	} {
		root := skillRepository(t, skillText)
		write(t, root, manifest.DefaultPath, "version: \"0.1\"\n"+test.declaration+"\n")
		assertSkillLoadError(t, root, test.want)
	}

	root := repository(t, minimal+"skills: {}\n")
	load(t, root, "")
}

func TestSkillSourceCanBeManifestDirectory(t *testing.T) {
	root := repository(t, "version: \"0.1\"\nskills:\n  review:\n    source: ./\n")
	write(t, root, "openlune/SKILL.md", skillText)
	document := load(t, root, "")
	setup, err := document.Resolve(client.CopilotCLI)
	if err != nil {
		t.Fatal(err)
	}

	skill := setup.Skills["review"]
	if skill.Source.Path != "." || skill.Metadata.Name != "native-review" || len(skill.Source.Files) == 0 {
		t.Fatalf("manifest-directory skill did not resolve: %#v", skill)
	}
}

func TestSkillTreeContainment(t *testing.T) {
	for _, test := range []struct {
		name   string
		target string
	}{
		{
			name:   "absolute",
			target: "/etc/passwd",
		},
		{
			name:   "escape skill",
			target: "../../instructions.md",
		},
		{
			name:   "dangling",
			target: "missing",
		},
		{
			name:   "directory cycle",
			target: ".",
		},
		{
			name:   "file cycle",
			target: "link",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := skillRepository(t, skillText)
			if err := os.Symlink(test.target, filepath.Join(root, "openlune/skills/source-folder/link")); err != nil {
				t.Fatal(err)
			}

			assertSkillLoadError(t, root, "skills.review-id.source")
		})
	}

	t.Run("source directory escape", func(t *testing.T) {
		root := skillRepository(t, skillText)
		if err := os.Symlink("../..", filepath.Join(root, "openlune/escape")); err != nil {
			t.Fatal(err)
		}

		write(t, root, manifest.DefaultPath, strings.Replace(skillOnly, "skills/source-folder", "escape", 1))
		assertSkillLoadError(t, root, "open skill directory")
	})

	t.Run("missing SKILL.md", func(t *testing.T) {
		root := skillRepository(t, skillText)
		if err := os.Rename(filepath.Join(root, "openlune/skills/source-folder/SKILL.md"), filepath.Join(root, "openlune/skills/source-folder/skill.md")); err != nil {
			t.Fatal(err)
		}

		assertSkillLoadError(t, root, "root SKILL.md")
	})

	t.Run("source must be directory", func(t *testing.T) {
		root := skillRepository(t, skillText)
		write(t, root, manifest.DefaultPath, strings.Replace(skillOnly, "skills/source-folder", "skills/source-folder/SKILL.md", 1))
		assertSkillLoadError(t, root, "open skill directory")
	})
}

func TestSkillContainedSymlinksMaterialize(t *testing.T) {
	root := skillRepository(t, skillText)
	write(t, root, "openlune/skills/source-folder/assets/data", "\xff\x00")

	for name, target := range map[string]string{
		"openlune/alias": "skills/source-folder",
		"openlune/skills/source-folder/asset-alias": "assets",
		"openlune/skills/source-folder/file-alias":  "assets/data",
	} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}

	write(t, root, manifest.DefaultPath, strings.Replace(skillOnly, "skills/source-folder", "./alias", 1))
	document := load(t, root, "")
	setup, err := document.Resolve(client.CopilotCLI)
	if err != nil {
		t.Fatal(err)
	}

	skill := setup.Skills["review-id"]
	if skill.Source.Path != "alias" || len(skill.Source.Files) != 4 {
		t.Fatalf("snapshot: %#v", skill.Source)
	}

	for _, name := range []string{"asset-alias/data", "assets/data", "file-alias"} {
		index := slices.IndexFunc(skill.Source.Files, func(file spec.SkillFile) bool { return file.Path == name })
		if index < 0 || !bytes.Equal(skill.Source.Files[index].Content, []byte{0xff, 0}) {
			t.Fatalf("link %q not materialized", name)
		}
	}
}

func TestSkillSpecialFilesFail(t *testing.T) {
	// Keep the socket path short enough for the host's Unix-domain path limit.
	root, err := os.MkdirTemp("", "ol-skill-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(root); err != nil {
			t.Errorf("remove socket fixture: %v", err)
		}
	})

	write(t, root, manifest.DefaultPath, "version: \"0.1\"\nskills:\n  review:\n    source: s\n")
	write(t, root, "openlune/s/SKILL.md", skillText)
	listener, err := net.Listen("unix", filepath.Join(root, "openlune/s/socket"))
	if err != nil {
		t.Skipf("Unix-domain socket fixture unavailable: %v", err)
	}
	defer listener.Close()

	assertSkillLoadError(t, root, "expected a regular file or directory")
}
