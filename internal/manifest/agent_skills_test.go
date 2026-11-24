package manifest_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
)

func TestAgentSkillReferences(t *testing.T) {
	for _, test := range []struct {
		name      string
		fields    string
		want      []string
		wantError string
	}{
		{
			name: "omitted",
		},
		{
			name:   "empty",
			fields: "    skills: []\n",
			want:   []string{},
		},
		{
			name:   "declared",
			fields: "    skills: [notes]\n",
			want:   []string{"notes"},
		},
		{
			name:      "undeclared",
			fields:    "    skills: [notes, release]\n",
			wantError: `agents.reviewer.skills[1]: unknown skill "release"`,
		},
		{
			name:      "native name is not an ID",
			fields:    "    skills: [repository-notes]\n",
			wantError: `agents.reviewer.skills[0]: unknown skill "repository-notes"`,
		},
		{
			name:      "duplicate",
			fields:    "    skills: [notes, notes]\n",
			wantError: `agents.reviewer.skills[1]: duplicate skill "notes"`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/agents/reviewer.md", "Review.\n")
			write(t, root, "openlune/skills/notes/SKILL.md", "---\nname: repository-notes\ndescription: Read the repository notes.\n---\n\nRead the notes.\n")
			write(t, root, "openlune/manifest.yaml", reviewer+test.fields+"skills:\n  notes:\n    source: skills/notes\n")

			document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("error = %v, want %q", err, test.wantError)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			setup, err := document.Resolve(client.ClaudeCode)
			if err != nil || !reflect.DeepEqual(setup.Agents["reviewer"].Skills, test.want) {
				t.Fatalf("skills = %#v, %v; want %#v", setup.Agents["reviewer"].Skills, err, test.want)
			}

			if len(test.want) != 0 {
				setup.Agents["reviewer"].Skills[0] = "changed"

				fresh, err := document.Resolve(client.ClaudeCode)
				if err != nil || !reflect.DeepEqual(fresh.Agents["reviewer"].Skills, test.want) {
					t.Fatal("resolved skills alias the manifest", err)
				}
			}
		})
	}
}
