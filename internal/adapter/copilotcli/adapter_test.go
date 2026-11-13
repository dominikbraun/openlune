package copilotcli_test

import (
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/copilotcli"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestModelAndEffortRendering(t *testing.T) {
	for _, test := range []struct {
		name   string
		model  *string
		effort *string
	}{
		{name: "omitted"},
		{
			name:  "model only",
			model: setting("provider/team-model:revision@custom"),
		},
		{
			name:   "effort only",
			effort: setting("high"),
		},
		{
			name:   "both",
			model:  setting("claude-sonnet-4.6"),
			effort: setting("max"),
		},
		{
			name:  "literal model metadata",
			model: setting("provider/\"model\"\n---\ntools: [execute]"),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			setup := spec.Setup{Agents: map[string]spec.Agent{"reviewer": {
				Name:         "reviewer",
				Description:  "Review.",
				Instructions: spec.Source{Content: []byte("Review body.\n")},
				Model:        test.model,
				Effort:       test.effort,
			}}}
			compilation, err := (copilotcli.Adapter{}).Compile(setup)
			if err != nil {
				t.Fatal(err)
			}

			repeated, err := (copilotcli.Adapter{}).Compile(setup)
			if err != nil || !reflect.DeepEqual(compilation, repeated) {
				t.Fatal("settings rendering is nondeterministic", err)
			}

			frontmatter, body, found := strings.Cut(strings.TrimPrefix(string(compilation.Files[0].Content), "---\n"), "---\n\n")
			var metadata struct {
				Name        string  `yaml:"name"`
				Description string  `yaml:"description"`
				Model       *string `yaml:"model"`
				Effort      *string `yaml:"reasoning-effort"`
			}
			decoder := yaml.NewDecoder(strings.NewReader(frontmatter))
			decoder.KnownFields(true)
			if !found || decoder.Decode(&metadata) != nil || !reflect.DeepEqual(metadata.Model, test.model) || !reflect.DeepEqual(metadata.Effort, test.effort) || body != "Review body.\n" {
				t.Fatalf("native metadata or prompt changed: %s", compilation.Files[0].Content)
			}

			model := adapter.Setting{Inherited: test.model == nil}
			effort := adapter.Setting{Inherited: test.effort == nil}
			if test.model != nil {
				model.Value = *test.model
			}
			if test.effort != nil {
				effort.Value = *test.effort
			}

			if compilation.Agents["reviewer"].Model != model || compilation.Agents["reviewer"].Effort != effort {
				t.Fatal("configured settings were reported as inherited or changed")
			}

			if test.model != nil || test.effort != nil {
				if !strings.Contains(strings.Join(compilation.Disclosures, "\n"), "unsupported requests can fall back to session settings") {
					t.Fatal("missing native fallback disclosure")
				}
			}

			if test.model != nil {
				*test.model = "changed"
			}
			if test.effort != nil {
				*test.effort = "changed"
			}

			if !reflect.DeepEqual(compilation, repeated) {
				t.Fatal("compilation aliases mutable settings")
			}
		})
	}
}

func TestEffortValues(t *testing.T) {
	for _, effort := range []string{"low", "medium", "high", "xhigh", "max"} {
		compilation, err := (copilotcli.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"reviewer": {
			Name:   "reviewer",
			Effort: &effort,
		}}})
		if err != nil || compilation.Agents["reviewer"].Effort.Value != effort {
			t.Fatalf("effort %q was rejected or changed: %v", effort, err)
		}
	}
}

func TestInvalidSettings(t *testing.T) {
	for field, values := range map[string][]string{
		"model":  {"", " \t", "bad\x00model", "\xff"},
		"effort": {"", " high", "high ", "High", "auto", "unknown", "high\n"},
	} {
		for _, value := range values {
			agent := spec.Agent{Name: "reviewer"}
			if field == "model" {
				agent.Model = &value
			} else {
				agent.Effort = &value
			}

			compilation, err := (copilotcli.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"reviewer": agent}})
			if err == nil || !strings.Contains(err.Error(), "agent \"reviewer\" "+field) || len(compilation.Files) != 0 {
				t.Fatalf("invalid %s %q: compilation=%#v error=%v", field, value, compilation, err)
			}
		}
	}
}

func setting(value string) *string { return &value }
