package manifest_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/spec"
)

const minimal = "version: \"0.1\"\ninstructions:\n  project:\n    source: instructions.md\n"
const reviewer = "version: \"0.1\"\nagents:\n  reviewer:\n    description: Review changes.\n    instructions: agents/reviewer.md\n"

func TestOfflineFixturesResolveIndependently(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", "")

	write(t, root, "openlune/instructions.md", "# Project guidance\n\nKeep changes focused.\n")
	write(t, root, "openlune/agents/reviewer.md", "# Reviewer\n\nReview changes without editing files.\n")
	write(t, root, "openlune/skills/repository-notes/SKILL.md", "---\nname: repository-notes\ndescription: Summarize repository changes.\n---\n# Repository notes\n\nSummarize changes.\n")
	write(t, root, "openlune/manifest.yaml", `version: "0.1"
instructions:
  project:
    source: instructions.md
agents:
  reviewer:
    description: Review changes for correctness and maintainability.
    instructions: agents/reviewer.md
    capabilities: [files.read, files.find, files.search]
    skills: [repository-notes]
    mcp: [runtime-probe]
skills:
  repository-notes:
    source: skills/repository-notes
mcp:
  runtime-probe:
    transport: stdio
    command: python3
    args: [openlune/probe.py]
    install:
      tools:
        - tool: python
          version: "3.13.9"
`)
	write(t, root, "openlune/instructions-only.yaml", minimal)
	write(t, root, "openlune/client-settings.yaml", `version: "0.1"
instructions:
  project:
    source: instructions.md
agents:
  reviewer:
    description: Review changes for correctness and maintainability.
    instructions: agents/reviewer.md
    capabilities: [files.read, files.find, files.search]
    clients:
      claude-code:
        model: sonnet
        effort: high
        capabilities: []
      copilot:
        capabilities: [files.read]
  inherited:
    description: Explain a proposed change using client defaults.
    instructions: agents/reviewer.md
  no-tools:
    description: Review supplied context without optional tools.
    instructions: agents/reviewer.md
    capabilities: []
`)

	write(t, home, "CLAUDE.md", "user-owned home instructions\n")
	write(t, root, "CLAUDE.md", "user-owned project instructions\n")
	beforeRoot, beforeHome := snapshot(t, root), snapshot(t, home)

	for _, name := range []string{"manifest.yaml", "instructions-only.yaml", "client-settings.yaml"} {
		t.Run(name, func(t *testing.T) {
			document := load(t, root, "openlune/"+name)
			for _, id := range []client.ID{client.Copilot, client.ClaudeCode} {
				setup, err := document.Resolve(id)
				if err != nil {
					t.Fatal(err)
				}

				if setup.Instructions == nil || setup.Instructions["project"].Source.Path != "instructions.md" {
					t.Fatalf("instructions missing: %#v", setup)
				}

				assertSource(t, root, setup.Instructions["project"].Source)

				for agentID, agent := range setup.Agents {
					if agent.Name != agentID {
						t.Fatalf("name = %q, want %q", agent.Name, agentID)
					}

					assertSource(t, root, agent.Instructions)
				}

				if name == "instructions-only.yaml" {
					if len(setup.Agents) != 0 {
						t.Fatal("instructions-only fixture produced agents")
					}

					continue
				}

				agent := setup.Agents["reviewer"]

				if name == "client-settings.yaml" {
					if setup.Agents["inherited"].Capabilities != nil || setup.Agents["no-tools"].Capabilities == nil || len(setup.Agents["no-tools"].Capabilities) != 0 {
						t.Fatal("lost omitted versus explicitly empty capabilities")
					}

					if id == client.ClaudeCode {
						if agent.Capabilities == nil || len(agent.Capabilities) != 0 || agent.Model == nil || *agent.Model != "sonnet" || agent.Effort == nil || *agent.Effort != "high" {
							t.Fatalf("Claude settings: %#v", agent)
						}
					} else if !reflect.DeepEqual(agent.Capabilities, []spec.Capability{"files.read"}) || agent.Model != nil || agent.Effort != nil {
						t.Fatalf("Copilot inherited another client's settings: %#v", agent)
					}
				} else if len(agent.Capabilities) != 3 || agent.Model != nil || agent.Effort != nil {
					t.Fatalf("default reviewer: %#v", agent)
				}

				setup.Agents["reviewer"] = spec.Agent{}
				fresh, err := document.Resolve(id)
				if err != nil || fresh.Agents["reviewer"].Name != "reviewer" {
					t.Fatalf("resolution shares its resource maps: %#v, %v", fresh, err)
				}
			}
		})
	}

	if !reflect.DeepEqual(beforeRoot, snapshot(t, root)) || !reflect.DeepEqual(beforeHome, snapshot(t, home)) {
		t.Fatal("loading or resolution changed repository/home files")
	}
}

func TestDiscoveryAndNormalization(t *testing.T) {
	root := repository(t, minimal)
	document := load(t, root, "")

	if document.Path != manifest.DefaultPath {
		t.Fatalf("path = %q", document.Path)
	}

	write(t, root, "config/custom.yaml", strings.ReplaceAll(minimal, "instructions.md", "./text//guide.txt"))
	write(t, root, "config/text/guide.txt", "Literal @outside.md and $(touch marker) are not evaluated.\n")
	document = load(t, root, "./config//custom.yaml")
	setup, err := document.Resolve(client.ClaudeCode)
	if err != nil || document.Path != "config/custom.yaml" || setup.Instructions["project"].Source.Path != "text/guide.txt" {
		t.Fatalf("custom discovery: %#v, %v", document, err)
	}

	for _, id := range []client.ID{"", "unknown", "copilot-cli", "gemini-cli"} {
		if _, err := document.Resolve(id); err == nil {
			t.Fatalf("resolved invalid client %q", id)
		}
	}

	if _, err := (manifest.Manifest{}).Resolve(client.ClaudeCode); err == nil {
		t.Fatal("resolved unloaded document")
	}

	// A nested supplied root must not discover an ancestor's manifest.
	nested := filepath.Join(root, "nested")

	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}

	if _, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: nested}); err == nil {
		t.Fatal("searched ancestor repositories")
	}
}

func TestEmptyManifestResolvesForEachClient(t *testing.T) {
	for _, fields := range []string{"", "instructions: null\nagents: {}\nskills: {}\nmcp: {}\n"} {
		t.Run(fmt.Sprintf("%q", fields), func(t *testing.T) {
			root := t.TempDir()
			write(t, root, manifest.DefaultPath, "version: '0.1'\n"+fields)
			document := load(t, root, "")

			for _, clientID := range []client.ID{client.Copilot, client.ClaudeCode} {
				setup, err := document.Resolve(clientID)
				if err != nil {
					t.Fatal(err)
				}

				if setup.Instructions != nil || len(setup.Agents) != 0 || len(setup.Skills) != 0 || len(setup.MCP) != 0 {
					t.Fatalf("empty manifest produced resources: %#v", setup)
				}
			}
		})
	}
}

func TestStrictSchema(t *testing.T) {
	cases := []struct {
		content string
		want    string
	}{
		{
			content: "",
			want:    "decode YAML",
		},
		{
			content: "[",
			want:    "decode YAML",
		},
		{
			content: "[]",
			want:    "cannot unmarshal",
		},
		{
			content: "{}",
			want:    "version",
		},
		{
			content: "version: \"0.2\"\n",
			want:    "unsupported format version",
		},
		{
			content: minimal + "---\n",
			want:    "exactly one",
		},
		{
			content: minimal + "---\n[",
			want:    "trailing YAML",
		},
		{
			content: minimal + "version: \"0.1\"\n",
			want:    "already defined",
		},
		{
			content: minimal + "unexpected: {}\n",
			want:    "unexpected",
		},
		{
			content: minimal + "mcp: {server: {transport: http, command: server}}\n",
			want:    "mcp",
		},
		{
			content: minimal + "provisioning: {}\n",
			want:    "provisioning",
		},
		{
			content: minimal + "automations: []\n",
			want:    "automations",
		},
		{
			content: "version: \"0.1\"\ninstructions: []\n",
			want:    "cannot unmarshal",
		},
		{
			content: "version: \"0.1\"\ninstructions: {source: instructions.md}\n",
			want:    "instructions.<id>.source",
		},
		{
			content: minimal + "  source: other.md\n",
			want:    "instructions.<id>.source",
		},
		{
			content: minimal + "  scoped: {}\n",
			want:    "instructions.scoped.source",
		},
		{
			content: minimal + "  scoped: {source: scoped.md, scope: [web]}\n",
			want:    "field scope",
		},
		{
			content: minimal + "  scoped: {source: scoped.md}\n",
			want:    "instructions.project already applies to the whole repository",
		},
		{
			content: minimal + "  scoped: {source: scoped.md, paths: []}\n",
			want:    "instructions.scoped.paths: expected at least one pattern",
		},
		{
			content: minimal + "commit: []\n",
			want:    "commit: expected at least one client",
		},
		{
			content: minimal + "commit: [claude-code, vscode]\n",
			want:    "commit[1]: unknown client \"vscode\"",
		},
		{
			content: minimal + "commit: [copilot, claude-code, copilot]\n",
			want:    "commit[2]: duplicate client \"copilot\"",
		},
		{
			content: minimal + "commit: claude-code\n",
			want:    "cannot unmarshal",
		},
		{
			content: minimal + "  scoped: {source: scoped.md, paths: [\"web/**\", \" \"]}\n",
			want:    "instructions.scoped.paths[1]",
		},
		{
			content: minimal + "  scoped: {source: scoped.md, paths: web/**}\n",
			want:    "cannot unmarshal",
		},
		{
			content: minimal + "  Scoped: {source: scoped.md, paths: [web]}\n",
			want:    "instructions.Scoped: invalid resource ID",
		},
		{
			content: strings.ReplaceAll(minimal, "instructions.md", "123"),
			want:    "instructions.project.source",
		},
		{
			content: strings.ReplaceAll(minimal, "instructions.md", "true"),
			want:    "instructions.project.source",
		},
		{
			content: minimal + "  other: *missing\n",
			want:    "YAML",
		},
		{
			content: minimal + "  ? [complex, key]\n  : value\n",
			want:    "cannot unmarshal",
		},
		{
			content: reviewer + "    model: sonnet\n",
			want:    "field model",
		},
		{
			content: reviewer + "    effort: max\n",
			want:    "agents.reviewer.effort",
		},
		{
			content: reviewer + "    nativeTools: [LSP]\n",
			want:    "nativeTools",
		},
		{
			content: strings.ReplaceAll(reviewer, "reviewer:", "bad/id:"),
			want:    "invalid resource ID",
		},
		{
			content: strings.ReplaceAll(reviewer, "reviewer:", "con.txt:"),
			want:    "invalid resource ID",
		},
		{
			content: reviewer + "    name: ' '\n",
			want:    "native name",
		},
		{
			content: reviewer + "    name: renamed-reviewer\n    name: another\n",
			want:    "already defined",
		},
		{
			content: reviewer + "    description: Again\n",
			want:    "already defined",
		},
		{
			content: strings.ReplaceAll(reviewer, "    description: Review changes.\n", ""),
			want:    "description",
		},
		{
			content: strings.ReplaceAll(reviewer, "    instructions: agents/reviewer.md\n", ""),
			want:    "instructions",
		},
		{
			content: strings.ReplaceAll(reviewer, "Review changes.", "\"  \""),
			want:    "nonblank string",
		},
		{
			content: reviewer + "    capabilities: files.read\n",
			want:    "cannot unmarshal",
		},
		{
			content: reviewer + "    capabilities: [files.read, files.read]\n",
			want:    "duplicate capability",
		},
		{
			content: reviewer + "    capabilities: [shell.execute]\n",
			want:    "unknown or unsupported capability",
		},
		{
			content: reviewer + "    capabilities: [3]\n",
			want:    "capabilities[0]",
		},
		{
			content: reviewer + "    clients: []\n",
			want:    "cannot unmarshal",
		},
		{
			content: reviewer + "    clients:\n      unknown: {}\n",
			want:    "unknown client",
		},
		{
			content: reviewer + "    clients:\n      copilot-cli: {}\n",
			want:    "unknown client",
		},
		{
			content: reviewer + "    clients:\n      gemini-cli: {}\n",
			want:    "unknown client",
		},
		{
			content: reviewer + "    clients:\n      claude-code:\n        native_tools: [LSP]\n",
			want:    "field native_tools not found",
		},
		{
			content: reviewer + "    clients:\n      claude-code:\n        effort: \"\"\n",
			want:    "clients.claude-code.effort",
		},
		{
			content: reviewer + "    clients:\n      claude-code:\n        capabilities: [unknown]\n",
			want:    "unknown or unsupported capability",
		},
		{
			content: reviewer + "    clients:\n      claude-code:\n        model: sonnet\n        model: opus\n",
			want:    "already defined",
		},
		{
			content: reviewer + "    clients:\n      claude-code: {}\n      claude-code: {}\n",
			want:    "already defined",
		},
		{
			content: reviewer + "  reviewer: {}\n",
			want:    "already defined",
		},
		{
			content: reviewer + "  another:\n    name: reviewer\n    description: Another.\n    instructions: agents/reviewer.md\n",
			want:    "duplicate native name",
		},
	}

	for index, test := range cases {
		t.Run(fmt.Sprintf("%02d_%s", index, test.want), func(t *testing.T) {
			root := repository(t, test.content)
			document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})

			if err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(err.Error(), manifest.DefaultPath) {
				t.Fatalf("error = %v, want %q with manifest path", err, test.want)
			}

			if !reflect.DeepEqual(document, manifest.Manifest{}) {
				t.Fatal("returned partial document")
			}
		})
	}
}

func TestPortableAgentEffort(t *testing.T) {
	for _, tc := range []struct {
		name, declaration, wantDefault string
	}{
		{"low", "    effort: low\n", "low"},
		{"medium", "    effort: medium\n", "medium"},
		{"high", "    effort: high\n", "high"},
		{"null", "    effort: null\n", ""},
		{"omitted", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := repository(t, reviewer+tc.declaration+`    clients:
      claude-code:
        effort: max
      copilot:
        effort: null
`)
			document := load(t, root, "")
			for _, id := range []client.ID{client.ClaudeCode, client.Copilot, client.Codex, client.Antigravity, client.GrokBuild} {
				setup, err := document.Resolve(id)
				if err != nil {
					t.Fatal(err)
				}
				want := tc.wantDefault
				if id == client.ClaudeCode {
					want = "max"
				}
				effort := setup.Agents["reviewer"].Effort
				if want == "" && effort != nil || want != "" && (effort == nil || *effort != want) {
					t.Fatalf("%s: effort = %v, want %q", id, effort, want)
				}
			}
		})
	}
	for _, value := range []string{"max", "xhigh", "inherit", "\"\""} {
		t.Run("invalid/"+value, func(t *testing.T) {
			root := repository(t, reviewer+"    effort: "+value+"\n")
			_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if err == nil || !strings.Contains(err.Error(), "agents.reviewer.effort") || !strings.Contains(err.Error(), "agents.reviewer.clients.<client>.effort") {
				t.Fatalf("error = %v, want both effort field paths", err)
			}
		})
	}
}

func TestClientSettingsResolvePerField(t *testing.T) {
	root := repository(t, reviewer+`    name: native-reviewer
    capabilities: [files.read]
    clients:
      claude-code:
        model: " sonnet "
      copilot:
        effort: high
`)
	document := load(t, root, "")

	for _, id := range []client.ID{client.ClaudeCode, client.Copilot} {
		setup, err := document.Resolve(id)
		if err != nil {
			t.Fatal(err)
		}

		agent, exists := setup.Agents["reviewer"]

		if !exists || agent.Name != "native-reviewer" || !reflect.DeepEqual(agent.Capabilities, []spec.Capability{"files.read"}) {
			t.Fatalf("ownership ID, native name, or shared capabilities changed: %#v", setup)
		}

		if id == client.ClaudeCode {
			if agent.Model == nil || *agent.Model != " sonnet " || agent.Effort != nil {
				t.Fatalf("Claude settings not preserved independently: %#v", agent)
			}
		} else if agent.Model != nil || agent.Effort == nil || *agent.Effort != "high" {
			t.Fatalf("Copilot settings not preserved independently: %#v", agent)
		}
	}
}

func TestInstructionFrontmatterIsLiteralText(t *testing.T) {
	for _, content := range []string{
		"---\ntitle: Project guidance\n---\nFollow these conventions.\n",
		"\ufeff\n---\r\nmodel: sonnet\r\n---\r\nGuidance.\r\n",
		"---\n\nA leading Markdown separator.\n",
	} {
		t.Run(fmt.Sprintf("%q", content), func(t *testing.T) {
			root := repository(t, minimal)
			write(t, root, "openlune/instructions.md", content)
			loadedManifest := load(t, root, "")
			setup, err := loadedManifest.Resolve(client.ClaudeCode)
			if err != nil || string(setup.Instructions["project"].Source.Content) != content {
				t.Fatalf("project instruction text was rejected or changed: %v", err)
			}

			// Prompt text stays literal even when it resembles native metadata.
			combined := minimal + strings.TrimPrefix(reviewer, "version: \"0.1\"\n")
			combined = strings.ReplaceAll(combined, "agents/reviewer.md", "instructions.md")
			write(t, root, manifest.DefaultPath, combined)
			loadedManifest = load(t, root, "")
			setup, err = loadedManifest.Resolve(client.ClaudeCode)
			if err != nil || string(setup.Agents["reviewer"].Instructions.Content) != content {
				t.Fatalf("agent prompt text was rejected or changed: %v", err)
			}
		})
	}

	// A later thematic separator is ordinary agent prompt content.
	root := repository(t, reviewer)
	content := "# Review guidance\n\n---\n\nReport actionable findings.\n"
	write(t, root, "openlune/agents/reviewer.md", content)
	loadedManifest := load(t, root, "")
	setup, err := loadedManifest.Resolve(client.ClaudeCode)
	if err != nil || string(setup.Agents["reviewer"].Instructions.Content) != content {
		t.Fatalf("ordinary Markdown separator was rejected or changed: %v", err)
	}
}

func TestDiagnosticLocations(t *testing.T) {
	root := repository(t, reviewer+"    model: sonnet\n    effrot: high\n")
	_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})

	for _, part := range []string{manifest.DefaultPath, "line 6: field model not found; line 7: field effrot not found"} {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Fatalf("diagnostic missing %q: %v", part, err)
		}
	}

	// Go type names and the decoder's line breaks mean nothing to a maintainer.
	if strings.Contains(err.Error(), "agentDeclaration") || strings.Contains(err.Error(), "\n") {
		t.Fatalf("diagnostic exposes decoder internals: %v", err)
	}
}

func TestMissingManifestNamesPathAndDirectory(t *testing.T) {
	root := repository(t, minimal)

	for _, manifestPath := range []string{"mistyped.yaml", "absent/manifest.yaml"} {
		_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{
			RepositoryRoot: root,
			Path:           manifestPath,
		})
		if err == nil || !strings.Contains(err.Error(), strconv.Quote(manifestPath)+" does not exist in "+root) {
			t.Fatalf("missing %s: %v", manifestPath, err)
		}
	}
}

// A manifest path that names a directory, or that descends through a file,
// is reported as that path rather than as a missing manifest.
func TestManifestMustBeARegularFile(t *testing.T) {
	root := repository(t, minimal)
	write(t, root, "openlune/notes.yaml", minimal)

	if err := os.Mkdir(filepath.Join(root, "openlune/folder.yaml"), 0700); err != nil {
		t.Fatal(err)
	}

	for _, manifestPath := range []string{"openlune/folder.yaml", "openlune/notes.yaml/manifest.yaml", "openlune/notes.yaml/nested/manifest.yaml"} {
		_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{
			RepositoryRoot: root,
			Path:           manifestPath,
		})
		if err == nil || !strings.Contains(err.Error(), strconv.Quote(manifestPath)) || strings.Contains(err.Error(), "does not exist") {
			t.Fatalf("non-file manifest %s: %v", manifestPath, err)
		}
	}
}

func TestUnsafePathsAndSourceContents(t *testing.T) {
	for _, unsafe := range []string{"../outside.md", "dir/../instructions.md", "/etc/passwd", "C:/guide.md", `dir\guide.md`, "\x00", "."} {
		t.Run(fmt.Sprintf("%q", unsafe), func(t *testing.T) {
			// YAML double-quoted string escaping differs from Go only for NUL here.
			quoted := fmt.Sprintf("%q", unsafe)
			quoted = strings.ReplaceAll(quoted, `\x00`, `\0`)
			root := repository(t, strings.ReplaceAll(minimal, "instructions.md", quoted))
			_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})

			if err == nil || !strings.Contains(err.Error(), "instructions.project.source") {
				t.Fatalf("unsafe source accepted or lacked context: %v", err)
			}

			_, err = (manifest.FileLoader{}).Load(context.Background(), manifest.Request{
				RepositoryRoot: root,
				Path:           unsafe,
			})

			// A backslash separates path components on Windows, so this is a missing file there.
			expected := "manifest path"
			if runtime.GOOS == "windows" && unsafe == `dir\guide.md` {
				expected = `manifest "dir/guide.md"`
			}

			if err == nil || !strings.Contains(err.Error(), expected) {
				t.Fatalf("unsafe manifest accepted: %v", err)
			}
		})
	}

	for name, content := range map[string]string{
		"blank":       " \n\t",
		"bom-only":    "\ufeff \n\t",
		"invalidUTF8": "\xff",
		"nul":         "guide\x00text",
	} {
		t.Run(name, func(t *testing.T) {
			root := repository(t, reviewer)
			write(t, root, "openlune/agents/reviewer.md", content)
			_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})

			if err == nil || !strings.Contains(err.Error(), "agents.reviewer.instructions") || !strings.Contains(err.Error(), "agents/reviewer.md") {
				t.Fatalf("invalid source accepted or lacked context: %v", err)
			}
		})
	}
}

func TestFilesystemContainment(t *testing.T) {
	for _, scenario := range []string{"inside-file", "inside-directory", "outside-file", "outside-directory", "relative-outside-directory", "absolute-inside", "dangling", "loop", "manifest-link", "manifest-link-escape", "manifest-directory-inside", "manifest-directory-escape", "directory-source", "missing-source"} {
		t.Run(scenario, func(t *testing.T) {
			root := repository(t, minimal)
			outside := t.TempDir()
			write(t, outside, "secret.md", "Outside secret\n")
			write(t, root, "openlune/text/guide.md", "Inside guidance\n")
			source := "link.md"
			manifestPath := ""
			valid := false

			switch scenario {
			case "inside-file":
				link(t, "text/guide.md", filepath.Join(root, "openlune/link.md"))
				valid = true
			case "inside-directory":
				link(t, "text", filepath.Join(root, "openlune/link"))
				source = "link/guide.md"
				valid = true
			case "outside-file":
				write(t, root, "secret.md", "Outside manifest directory\n")
				link(t, "../secret.md", filepath.Join(root, "openlune/link.md"))
			case "outside-directory":
				link(t, outside, filepath.Join(root, "openlune/link"))
				source = "link/secret.md"
			case "relative-outside-directory":
				relative, err := filepath.Rel(filepath.Join(root, "openlune"), outside)
				if err != nil {
					t.Fatal(err)
				}

				link(t, relative, filepath.Join(root, "openlune/link"))
				source = "link/secret.md"
			case "absolute-inside":
				link(t, filepath.Join(root, "openlune/text/guide.md"), filepath.Join(root, "openlune/link.md"))
			case "dangling":
				link(t, "not-present", filepath.Join(root, "openlune/link.md"))
			case "loop":
				link(t, "link.md", filepath.Join(root, "openlune/link.md"))
			case "manifest-link":
				link(t, "manifest.yaml", filepath.Join(root, "openlune/linked.yaml"))
				manifestPath = "openlune/linked.yaml"
				source = "instructions.md"
				valid = true
			case "manifest-link-escape":
				write(t, root, "outside.yaml", minimal)
				link(t, "../outside.yaml", filepath.Join(root, "openlune/linked.yaml"))
				manifestPath = "openlune/linked.yaml"
			case "manifest-directory-inside":
				link(t, "openlune", filepath.Join(root, "alias"))
				manifestPath = "alias/manifest.yaml"
				source = "instructions.md"
				valid = true
			case "manifest-directory-escape":
				link(t, outside, filepath.Join(root, "external"))
				manifestPath = "external/manifest.yaml"
			case "directory-source":
				source = "text"
			case "missing-source":
				source = "missing.md"
			}

			write(t, root, manifest.DefaultPath, strings.ReplaceAll(minimal, "instructions.md", source))
			beforeRoot, beforeOutside := snapshot(t, root), snapshot(t, outside)
			_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{
				RepositoryRoot: root,
				Path:           manifestPath,
			})

			if (err == nil) != valid {
				t.Fatalf("valid=%v, error=%v", valid, err)
			}

			if !valid && !strings.Contains(err.Error(), "manifest") {
				t.Fatalf("missing error context: %v", err)
			}

			if !reflect.DeepEqual(beforeRoot, snapshot(t, root)) || !reflect.DeepEqual(beforeOutside, snapshot(t, outside)) {
				t.Fatal("loader mutated filesystem")
			}
		})
	}
}

func TestManifestAliasSourcesUseSelectedDirectory(t *testing.T) {
	root := t.TempDir()
	write(t, root, "openlune/configs/setup.yaml", minimal)
	write(t, root, "openlune/instructions.md", "Instructions beside the selected manifest.\n")
	write(t, root, "openlune/configs/instructions.md", "Instructions beside the link target.\n")
	link(t, "configs/setup.yaml", filepath.Join(root, "openlune/manifest.yaml"))
	document := load(t, root, "")
	setup, err := document.Resolve(client.Copilot)
	if err != nil {
		t.Fatal(err)
	}

	if document.Path != manifest.DefaultPath || string(setup.Instructions["project"].Source.Content) != "Instructions beside the selected manifest.\n" {
		t.Fatalf("manifest alias changed source resolution: %#v", setup.Instructions)
	}
}

func TestCancellationAndRequiredRepository(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := (manifest.FileLoader{}).Load(ctx, manifest.Request{RepositoryRoot: t.TempDir()})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}

	if _, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{}); err == nil || !strings.Contains(err.Error(), "RepositoryRoot") {
		t.Fatalf("missing repository: %v", err)
	}
}

func repository(t *testing.T, content string) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, manifest.DefaultPath, content)
	write(t, root, "openlune/instructions.md", "Project guidance\n")
	write(t, root, "openlune/agents/reviewer.md", "Reviewer guidance\n")

	return root
}

func load(t *testing.T, root, manifestPath string) manifest.Manifest {
	t.Helper()
	document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{
		RepositoryRoot: root,
		Path:           manifestPath,
	})
	if err != nil {
		t.Fatal(err)
	}

	return document
}

func write(t *testing.T, root, name, content string) {
	t.Helper()
	filename := filepath.Join(root, name)

	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func link(t *testing.T, target, name string) {
	t.Helper()

	if err := os.Symlink(target, name); err != nil {
		if errors.Is(err, syscall.Errno(1314)) {
			t.Skip("symlink creation requires Windows Developer Mode or privilege")
		}
		t.Fatal(err)
	}
}

func assertSource(t *testing.T, root string, source spec.Source) {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, "openlune", source.Path))
	if err != nil || string(content) != string(source.Content) {
		t.Fatalf("source %q bytes changed: %v", source.Path, err)
	}
}

func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := make(map[string]string)
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		relative, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}

		if entry.IsDir() {
			files[relative+"/"] = ""

			return nil
		}

		if entry.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(name)
			files[relative] = "symlink:" + target

			return err
		}

		content, err := os.ReadFile(name)
		files[relative] = string(content)

		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	return files
}

func TestStandardYAMLBehavior(t *testing.T) {
	for name, content := range map[string]string{
		"unquoted version": strings.Replace(minimal, `"0.1"`, `0.1`, 1),
		"empty skills":     minimal + "skills: {}\n",
		"null skills":      minimal + "skills: null\n",
		"anchor":           strings.Replace(minimal, "source: instructions.md", "source: &source instructions.md", 1),
		"alias":            minimal + "agents:\n  reviewer:\n    description: Review changes.\n    instructions: instructions.md\n    capabilities: &tools [files.read]\n    clients:\n      claude-code:\n        capabilities: *tools\n",
		"merge":            "version: \"0.1\"\ninstructions:\n  project:\n    <<: {source: instructions.md}\n",
		"scalar tag":       strings.Replace(minimal, "source: instructions.md", "source: !text instructions.md", 1),
		"null optional":    reviewer + "    name: null\n    capabilities: null\n    clients:\n      claude-code:\n        capabilities: null\n        model: null\n        effort: null\ninstructions: null\n",
	} {
		t.Run(name, func(t *testing.T) {
			load(t, repository(t, content), "")
		})
	}
}

func TestYAMLScalarConversionAndEmptyOverrides(t *testing.T) {
	root := repository(t, `version: 0.1
agents:
  reviewer:
    description: 123
    instructions: 456
    capabilities: [files.read]
    clients:
      claude-code:
        capabilities: []
        model: 789
        effort: null
`)
	write(t, root, "openlune/456", "Review these changes.\n")
	document := load(t, root, "")
	claude, err := document.Resolve(client.ClaudeCode)
	if err != nil {
		t.Fatal(err)
	}

	agent := claude.Agents["reviewer"]

	if agent.Description != "123" || agent.Instructions.Path != "456" || agent.Model == nil || *agent.Model != "789" || agent.Effort != nil {
		t.Fatalf("standard scalar conversion was lost: %+v", agent)
	}

	if agent.Capabilities == nil || len(agent.Capabilities) != 0 {
		t.Fatal("empty client capabilities did not replace the shared list")
	}

	copilot, err := document.Resolve(client.Copilot)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(copilot.Agents["reviewer"].Capabilities, []spec.Capability{"files.read"}) {
		t.Fatal("omitted client capabilities did not preserve the shared list")
	}
}

func TestPortableResourceIDs(t *testing.T) {
	for _, id := range []string{"my_server", "2fa-helper", "release.v2", strings.Repeat("a", 65), "com12"} {
		t.Run(id, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/agents/reviewer.md", "Review.")
			write(t, root, "openlune/manifest.yaml", strings.Replace(reviewer, "reviewer:", id+":", 1))
			document := load(t, root, "openlune/manifest.yaml")
			if _, err := document.Resolve(client.Copilot); err != nil {
				t.Fatal(err)
			}
		})
	}

	for _, id := range []string{"", ".", "..", "../escape", `a\b`, "a/b", "Upper", "a\x00b", "a\nb", "a:b", "a?b", "a*b", "a<b", "a>b", "a|b", `a"b`, "trailing.", "trailing ", "con", "nul.txt", "lpt1", "com¹.log"} {
		t.Run(fmt.Sprintf("%q", id), func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/agents/reviewer.md", "Review.")
			write(t, root, "openlune/manifest.yaml", strings.Replace(reviewer, "reviewer:", fmt.Sprintf("%q:", id), 1))
			_, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if err == nil {
				t.Fatalf("accepted unsafe ID %q", id)
			}
		})
	}
}

func TestScopedInstructionsKeepDeclaredPatterns(t *testing.T) {
	root := repository(t, minimal+"  frontend:\n    source: frontend.md\n    paths: [\"web/**\", \"src/*.{ts,tsx}\"]\n")
	write(t, root, "openlune/frontend.md", "Frontend guidance\n")
	document := load(t, root, "")

	setup, err := document.Resolve(client.Copilot)
	if err != nil {
		t.Fatal(err)
	}

	if setup.Instructions["project"].Paths != nil || !slices.Equal(setup.Instructions["frontend"].Paths, []string{"web/**", "src/*.{ts,tsx}"}) || string(setup.Instructions["frontend"].Source.Content) != "Frontend guidance\n" {
		t.Fatalf("instructions = %#v", setup.Instructions)
	}

	write(t, root, manifest.DefaultPath, "version: \"0.1\"\ninstructions:\n  frontend:\n    source: frontend.md\n    paths: [web]\n")
	if setup, err := load(t, root, "").Resolve(client.Copilot); err != nil || len(setup.Instructions) != 1 {
		t.Fatalf("scoped instructions without a repository-wide entry: %#v, %v", setup.Instructions, err)
	}
}

func TestCommitListsClientsInDeclaredOrder(t *testing.T) {
	root := repository(t, minimal)
	if committed := load(t, root, "").Committed(); committed != nil {
		t.Fatalf("omitted commit lists %#v", committed)
	}

	write(t, root, manifest.DefaultPath, minimal+"commit: [grok-build, claude-code]\n")
	document := load(t, root, "")
	committed := document.Committed()

	if !slices.Equal(committed, []client.ID{client.GrokBuild, client.ClaudeCode}) {
		t.Fatalf("committed = %#v", committed)
	}

	committed[0] = client.Codex
	if document.Committed()[0] != client.GrokBuild {
		t.Fatal("Committed aliases the manifest's list")
	}
}
