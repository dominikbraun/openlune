package manifest_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestNativeToolsResolveOnlySelectedClient(t *testing.T) {
	root := t.TempDir()
	write(t, root, "openlune/agents/reviewer.md", "Review the changes.\n")
	write(t, root, "openlune/manifest.yaml", reviewer+`    capabilities: [files.read]
    clients:
      copilot:
        nativeTools: [web, web]
      claude-code:
        capabilities: []
        nativeTools: ["Agent(worker, researcher)", FutureTool-v2]
`)
	document := load(t, root, manifest.DefaultPath)

	for _, id := range []client.ID{client.Copilot, client.ClaudeCode} {
		setup, err := document.Resolve(id)
		if err != nil {
			t.Fatal(err)
		}

		want := []string{"web", "web"}
		capabilities := []spec.Capability{"files.read"}
		if id == client.ClaudeCode {
			want = []string{"Agent(worker, researcher)", "FutureTool-v2"}
			capabilities = []spec.Capability{}
		}

		agent := setup.Agents["reviewer"]
		if !reflect.DeepEqual(agent.NativeTools, want) || !reflect.DeepEqual(agent.Capabilities, capabilities) {
			t.Fatalf("%s resolved unexpected settings: %#v", id, agent)
		}

		agent.NativeTools[0] = "changed"
		fresh, err := document.Resolve(id)
		if err != nil || !reflect.DeepEqual(fresh.Agents["reviewer"].NativeTools, want) {
			t.Fatal("native requests alias manifest", err)
		}
	}
}

func TestNativeToolDeclarationValidation(t *testing.T) {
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
			name:   "null",
			fields: "    clients:\n      claude-code:\n        nativeTools: null\n",
		},
		{
			name:   "empty",
			fields: "    clients:\n      claude-code:\n        nativeTools: []\n",
			want:   []string{},
		},
		{
			name:      "blank in unselected client",
			fields:    "    clients:\n      copilot:\n        nativeTools: [\"\"]\n",
			wantError: "nativeTools[0]",
		},
		{
			name:      "scalar",
			fields:    "    clients:\n      claude-code:\n        nativeTools: Bash\n",
			wantError: "cannot unmarshal",
		},
		{
			name:      "no shared native field",
			fields:    "    nativeTools: [Bash]\n",
			wantError: "field nativeTools not found",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/agents/reviewer.md", "Review.\n")
			write(t, root, "openlune/manifest.yaml", reviewer+test.fields)
			document, err := (manifest.FileLoader{}).Load(context.Background(), manifest.Request{RepositoryRoot: root})
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatal("unexpected validation result", err)
				}

				return
			}
			if err != nil {
				t.Fatal(err)
			}

			setup, err := document.Resolve(client.ClaudeCode)
			if err != nil || !reflect.DeepEqual(setup.Agents["reviewer"].NativeTools, test.want) {
				t.Fatal("lost omitted versus empty native list", err)
			}
		})
	}
}

func TestAllClientOverridesPreserveExplicitSettings(t *testing.T) {
	for _, id := range []client.ID{client.Copilot, client.ClaudeCode, client.Codex, client.Antigravity, client.Cursor} {
		t.Run(string(id), func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "openlune/agents/reviewer.md", "Review the changes.\n")
			write(t, root, "openlune/manifest.yaml", reviewer+"    capabilities: [files.read]\n    clients:\n      "+string(id)+":\n        capabilities: []\n        nativeTools: [future-tool]\n        model: future-model\n        effort: high\n")
			document := load(t, root, manifest.DefaultPath)
			setup, err := document.Resolve(id)
			if err != nil {
				t.Fatal(err)
			}
			agent := setup.Agents["reviewer"]
			if agent.Capabilities == nil || len(agent.Capabilities) != 0 || !reflect.DeepEqual(agent.NativeTools, []string{"future-tool"}) || agent.Model == nil || *agent.Model != "future-model" || agent.Effort == nil || *agent.Effort != "high" {
				t.Fatalf("%s override lost explicit intent: %#v", id, agent)
			}
		})
	}
}
