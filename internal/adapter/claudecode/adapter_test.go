package claudecode_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/adapter/claudecode"
	"github.com/dominikbraun/openlune/internal/spec"

	"go.yaml.in/yaml/v3"
)

func TestModelAndEffortRendering(t *testing.T) {
	for _, test := range []struct {
		name   string
		model  *string
		effort *string
		fields string
	}{
		{name: "omitted"},
		{
			name:   "model only",
			model:  setting("sonnet"),
			fields: "model: \"sonnet\"\n",
		},
		{
			name:   "effort only",
			effort: setting("high"),
			fields: "effort: \"high\"\n",
		},
		{
			name:   "both",
			model:  setting("sonnet"),
			effort: setting("high"),
			fields: "model: \"sonnet\"\neffort: \"high\"\n",
		},
		{
			name:   "explicit inheritance",
			model:  setting("inherit"),
			effort: setting("medium"),
			fields: "model: \"inherit\"\neffort: \"medium\"\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			agent := spec.Agent{
				Name:         "reviewer",
				Description:  "Review.",
				Instructions: spec.Source{Content: []byte("review body\n")},
				Capabilities: []spec.Capability{"files.read"},
				Model:        test.model,
				Effort:       test.effort,
			}
			setup := spec.Setup{Agents: map[string]spec.Agent{"reviewer": agent}}
			compilation, err := (claudecode.Adapter{}).Compile(setup)
			if err != nil {
				t.Fatal(err)
			}

			repeated, err := (claudecode.Adapter{}).Compile(setup)
			if err != nil || !reflect.DeepEqual(compilation, repeated) {
				t.Fatal("settings compilation is nondeterministic", err)
			}

			native := string(compilation.Files[0].Content)
			frontmatter, body, found := strings.Cut(strings.TrimPrefix(native, "---\n"), "---\n\n")
			var metadata struct {
				Name        string   `yaml:"name"`
				Description string   `yaml:"description"`
				Tools       []string `yaml:"tools"`
				Model       *string  `yaml:"model"`
				Effort      *string  `yaml:"effort"`
			}
			decoder := yaml.NewDecoder(strings.NewReader(frontmatter))
			decoder.KnownFields(true)

			if !found || decoder.Decode(&metadata) != nil || body != string(agent.Instructions.Content) {
				t.Fatal("invalid native profile or changed prompt body")
			}

			if !reflect.DeepEqual(metadata.Model, test.model) || !reflect.DeepEqual(metadata.Effort, test.effort) {
				t.Fatalf("native settings differ from declarations: %#v", metadata)
			}

			expectedModel := adapter.Setting{Inherited: test.model == nil}
			expectedEffort := adapter.Setting{Inherited: test.effort == nil}

			if test.model != nil {
				expectedModel.Value = *test.model
			}

			if test.effort != nil {
				expectedEffort.Value = *test.effort
			}

			compiledAgent := compilation.Agents["reviewer"]

			if compiledAgent.Model != expectedModel || compiledAgent.Effort != expectedEffort {
				t.Fatalf("incorrect setting metadata: %#v", compiledAgent)
			}

			want := "---\nname: \"reviewer\"\ndescription: \"Review.\"\ntools: [\"Read\"]\n" + test.fields + "---\n\nreview body\n"

			if native != want {
				t.Fatalf("native settings fixture differs: %q", native)
			}

			if test.model != nil {
				*test.model = "changed"
			}

			if test.effort != nil {
				*test.effort = "changed"
			}

			if compilation.Agents["reviewer"].Model != expectedModel || compilation.Agents["reviewer"].Effort != expectedEffort || string(compilation.Files[0].Content) != native {
				t.Fatal("compiled settings alias mutable inputs")
			}
		})
	}
}

func TestModelAndEffortValues(t *testing.T) {
	for _, model := range []string{
		"sonnet", "opus", "haiku", "fable", "inherit", "default", "best", "opusplan",
		"sonnet[1m]", "claude-opus-5-5", "claude-sonnet-4-5-20250929[1m]",
		"sonnet[1M]", "gateway/team model?route=blue&revision=2", "模型/部署",
		" sonnet ", "sonnet\n", "sonnet\r", "sonnet\t", "sonnet\u202e",
		"sonnet\"\n---\neffort: max", "${MODEL}", "sonnet[", "sonnet[2m]",
		"arn:aws:bedrock:us-east-1:123456789012:inference-profile/us.anthropic.claude-sonnet-4-5-20250929-v1:0",
		"claude-sonnet-4-5@20250929", "Team_Deployment.v1+blue",
	} {
		t.Run(model, func(t *testing.T) {
			setup := spec.Setup{Agents: map[string]spec.Agent{"reviewer": {
				Name:         "reviewer",
				Description:  "Review.",
				Instructions: spec.Source{Content: []byte("body\n")},
				Model:        &model,
			}}}
			compilation, err := (claudecode.Adapter{}).Compile(setup)
			if err != nil || compilation.Agents["reviewer"].Model.Value != model {
				t.Fatalf("model was rejected or changed: %v", err)
			}

			frontmatter, body, found := strings.Cut(strings.TrimPrefix(string(compilation.Files[0].Content), "---\n"), "---\n\n")
			var metadata struct {
				Model  string  `yaml:"model"`
				Effort *string `yaml:"effort"`
			}

			if !found || yaml.Unmarshal([]byte(frontmatter), &metadata) != nil || metadata.Model != model || metadata.Effort != nil || body != "body\n" {
				t.Fatalf("literal model changed or escaped its metadata field: %q", compilation.Files[0].Content)
			}
		})
	}

	for _, effort := range []string{"low", "medium", "high", "xhigh", "max"} {
		t.Run(effort, func(t *testing.T) {
			setup := spec.Setup{Agents: map[string]spec.Agent{"reviewer": {
				Name:         "reviewer",
				Description:  "Review.",
				Instructions: spec.Source{Content: []byte("body\n")},
				Effort:       &effort,
			}}}
			compilation, err := (claudecode.Adapter{}).Compile(setup)
			if err != nil || compilation.Agents["reviewer"].Effort.Value != effort {
				t.Fatalf("effort was rejected or changed: %v", err)
			}
		})
	}
}

func TestInvalidModelAndEffortValues(t *testing.T) {
	for field, values := range map[string][]string{
		"model":  {"", " \t", "sonnet\x00", "\xff"},
		"effort": {"", " ", " high", "high ", "High", "auto", "unset", "ultracode", "maximum", "high\n"},
	} {
		for _, value := range values {
			t.Run(field+"/"+value, func(t *testing.T) {
				agent := spec.Agent{
					Name:         "reviewer",
					Description:  "Review.",
					Instructions: spec.Source{Content: []byte("body\n")},
				}

				if field == "model" {
					agent.Model = &value
				} else {
					agent.Effort = &value
				}

				compilation, err := (claudecode.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"reviewer": agent}})

				if err == nil || !strings.Contains(err.Error(), "agent \"reviewer\" "+field) || len(compilation.Files) != 0 {
					t.Fatalf("invalid setting was accepted or returned partial output: %#v %v", compilation, err)
				}
			})
		}
	}
}

func setting(value string) *string { return &value }

func TestPortableToolSelections(t *testing.T) {
	catalog := []struct {
		capability spec.Capability
		tools      []string
	}{
		{
			capability: "files.read",
			tools:      []string{"Read"},
		},
		{
			capability: "files.find",
			tools:      []string{"Glob"},
		},
		{
			capability: "files.search",
			tools:      []string{"Grep"},
		},
		{
			capability: "files.write",
			tools:      []string{"Edit", "Write", "NotebookEdit"},
		},
		{
			capability: "web.fetch",
			tools:      []string{"WebFetch"},
		},
		{
			capability: "web.search",
			tools:      []string{"WebSearch"},
		},
		{
			capability: "shell.exec",
			tools:      []string{"Bash", "PowerShell", "Monitor", "Read"},
		},
		{
			capability: "agents.delegate",
			tools:      []string{"Agent"},
		},
	}

	for selection := 0; selection < 1<<len(catalog); selection++ {
		capabilities := []spec.Capability{}
		want := []string{}

		for index, entry := range catalog {
			if selection&(1<<index) != 0 {
				capabilities = append(capabilities, entry.capability)

				for _, tool := range entry.tools {
					found := false

					for _, existing := range want {
						found = found || existing == tool
					}

					if !found {
						want = append(want, tool)
					}
				}
			}
		}

		compilation, err := (claudecode.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"worker": {
			Name:         "worker",
			Capabilities: capabilities,
		}}})
		if err != nil {
			t.Fatalf("%v: %v", capabilities, err)
		}

		if got := compilation.Agents["worker"].Tools; !reflect.DeepEqual(got, want) {
			t.Fatalf("%v: tools %v, want %v", capabilities, got, want)
		}
	}
}

func TestRestrictedNativeTools(t *testing.T) {
	for _, test := range []struct {
		capability spec.Capability
		selector   string
	}{
		{
			capability: "shell.exec",
			selector:   "Bash(go test *)",
		},
		{
			capability: "shell.exec",
			selector:   "PowerShell(Get-Content *)",
		},
		{
			capability: "shell.exec",
			selector:   "Read(logs/*)",
		},
		{
			capability: "web.fetch",
			selector:   "WebFetch(domain:example.com)",
		},
		{
			capability: "shell.exec",
			selector:   "Monitor(go test *)",
		},
		{
			capability: "web.search",
			selector:   "WebSearch(domain:example.com)",
		},
		{
			capability: "files.read",
			selector:   "Read(src/*)",
		},
		{
			capability: "files.find",
			selector:   "Glob(src/*)",
		},
		{
			capability: "files.search",
			selector:   "Grep(pattern)",
		},
		{
			capability: "files.write",
			selector:   "Edit(src/*)",
		},
		{
			capability: "agents.delegate",
			selector:   "Agent(worker)",
		},
		{
			capability: "agents.delegate",
			selector:   "Task(worker)",
		},
	} {
		agent := spec.Agent{
			Name:         "coordinator",
			Capabilities: []spec.Capability{test.capability},
			NativeTools:  []string{test.selector},
		}
		_, err := (claudecode.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"coordinator": agent}})
		if err == nil || !strings.Contains(err.Error(), "coordinator") || !strings.Contains(err.Error(), test.selector) || !strings.Contains(err.Error(), "remove the capabilities") {
			t.Fatalf("overlapping selector %q: %v", test.selector, err)
		}

		agent.Capabilities = []spec.Capability{}
		compilation, err := (claudecode.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"coordinator": agent}})
		if err != nil || !reflect.DeepEqual(compilation.Agents["coordinator"].Tools, []string{test.selector}) {
			t.Fatalf("native-only selector %q changed or rejected: %v", test.selector, err)
		}
	}
}

func TestInheritedTools(t *testing.T) {
	compilation, err := (claudecode.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"worker": {Name: "worker"}}})
	if err != nil {
		t.Fatal(err)
	}

	if agent := compilation.Agents["worker"]; agent.Tools != nil || !agent.Capabilities.Inherited || strings.Contains(string(compilation.Files[0].Content), "tools:") {
		t.Fatalf("omitted tools lost inheritance: %#v", agent)
	}
}

func TestRestrictedReadReportsEveryConflictingCapability(t *testing.T) {
	_, err := (claudecode.Adapter{}).Compile(spec.Setup{Agents: map[string]spec.Agent{"worker": {
		Name:         "worker",
		Capabilities: []spec.Capability{"files.read", "shell.exec"},
		NativeTools:  []string{"Read(logs/*)"},
	}}})
	if err == nil {
		t.Fatal("restricted Read was broadened")
	}

	for _, context := range []string{"claude-code", "worker", "Read(logs/*)", "files.read", "shell.exec", "remove"} {
		if !strings.Contains(err.Error(), context) {
			t.Fatalf("missing %q context: %v", context, err)
		}
	}
}
