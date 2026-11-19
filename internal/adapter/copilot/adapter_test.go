package copilot_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/copilot"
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
			compilation, err := (copilot.Adapter{}).Compile(setup)
			if err != nil {
				t.Fatal(err)
			}

			repeated, err := (copilot.Adapter{}).Compile(setup)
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
	for _, effort := range []string{"low", "medium", "high", "xhigh", "max", "minimal", "none", "future-effort"} {
		compilation, err := (copilot.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"reviewer": {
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
		"effort": {"", " \t", "bad\x00effort", "\xff"},
	} {
		for _, value := range values {
			agent := spec.Agent{Name: "reviewer"}
			if field == "model" {
				agent.Model = &value
			} else {
				agent.Effort = &value
			}

			compilation, err := (copilot.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"reviewer": agent}})
			if err == nil || !strings.Contains(err.Error(), "agent \"reviewer\" "+field) || len(compilation.Files) != 0 {
				t.Fatalf("invalid %s %q: compilation=%#v error=%v", field, value, compilation, err)
			}
		}
	}
}

func setting(value string) *string { return &value }

func TestPortableTools(t *testing.T) {
	for _, test := range []struct {
		name         string
		capabilities []spec.Capability
		native       []string
		tools        []string
		deviation    string
	}{
		{name: "inherited"},
		{
			name:         "empty",
			capabilities: []spec.Capability{},
			tools:        []string{},
		},
		{
			name:         "fetch",
			capabilities: []spec.Capability{"web.fetch"},
			tools:        []string{"web_fetch"},
		},
		{
			name:         "search alone",
			capabilities: []spec.Capability{"web.search"},
			tools:        []string{"web"},
			deviation:    `No native tool grants web.search alone; "web" also grants web.fetch.`,
		},
		{
			name:         "web combined",
			capabilities: []spec.Capability{"web.fetch", "web.search"},
			tools:        []string{"web_fetch", "web"},
		},
		{
			name:         "shell",
			capabilities: []spec.Capability{"shell.exec"},
			tools:        []string{"execute"},
		},
		{
			name:         "delegate",
			capabilities: []spec.Capability{"agents.delegate"},
			tools:        []string{"agent"},
		},
		{
			name:         "all new capabilities",
			capabilities: []spec.Capability{"web.fetch", "web.search", "shell.exec", "agents.delegate"},
			tools:        []string{"web_fetch", "web", "execute", "agent"},
		},
		{
			name:         "native only",
			capabilities: []spec.Capability{},
			native:       []string{"future_tool"},
			tools:        []string{"future_tool"},
		},
		{
			name:         "native addition",
			capabilities: []spec.Capability{"web.fetch", "agents.delegate"},
			native:       []string{"future_tool"},
			tools:        []string{"web_fetch", "agent", "future_tool"},
		},
		{
			name:         "file find alone",
			capabilities: []spec.Capability{"files.find"},
			tools:        []string{"search"},
			deviation:    `No native tool grants files.find alone; "search" also grants files.search.`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			compilation, err := (copilot.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"probe": {
				Name:         "probe",
				Capabilities: test.capabilities,
				NativeTools:  test.native,
			}}})
			if err != nil {
				t.Fatal(err)
			}

			var deviation string
			if len(compilation.Deviations) != 0 {
				deviation = compilation.Deviations[0].Message
			}

			if deviation != test.deviation || len(compilation.Deviations) > 1 {
				t.Fatalf("deviations = %#v, want %q", compilation.Deviations, test.deviation)
			}

			agent := compilation.Agents["probe"]
			if !reflect.DeepEqual(agent.Tools, test.tools) || agent.Capabilities.Inherited != (test.capabilities == nil) {
				t.Fatalf("tools = %#v, inherited = %v", agent.Tools, agent.Capabilities.Inherited)
			}

			for capability, disclosure := range map[spec.Capability]string{
				"web.fetch":       "Web tools fetch remote content",
				"shell.exec":      "Shell execution can read or modify files",
				"agents.delegate": "agents with their own profiles",
			} {
				if slices.Contains(test.capabilities, capability) && !strings.Contains(strings.Join(agent.Capabilities.Disclosures, "\n"), disclosure) {
					t.Fatalf("missing disclosure for %s", capability)
				}
			}

			frontmatter, _, _ := strings.Cut(strings.TrimPrefix(string(compilation.Files[0].Content), "---\n"), "---\n\n")

			var metadata map[string]any
			if err := yaml.Unmarshal([]byte(frontmatter), &metadata); err != nil {
				t.Fatal(err)
			}

			_, present := metadata["tools"]
			if present != (test.capabilities != nil) {
				t.Fatal("tools omission changed")
			}
		})
	}
}
