package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestCompactEnvironmentPreservesChoicesAndEscapesAtNarrowWidth(t *testing.T) {
	result := planning.Result{
		Compilation: adapter.Compilation{
			Agents: map[string]adapter.AgentCompilation{
				"empty": {
					NativeName:   "Review café\x1b[2J",
					Description:  "A long 日本語 description with a literal \\n and control \u202e.",
					Capabilities: adapter.CapabilityMapping{Requested: []spec.Capability{}},
					Model:        adapter.Setting{Inherited: true},
					Effort:       adapter.Setting{Inherited: true},
				},
				"inherited": {
					Capabilities: adapter.CapabilityMapping{Inherited: true},
					Model:        adapter.Setting{Value: "custom-model"},
					Effort:       adapter.Setting{Value: "high"},
				},
			},
			MCP: map[string]adapter.MCPCompilation{
				"pending": {Inherited: true},
				"empty":   {Tools: []string{}},
			},
		},
		MCP: mcp.Plan{Servers: []mcp.ServerPlan{
			{
				ID:             "pending",
				Status:         mcp.Unresolved,
				Recipe:         &provision.Recipe{},
				Initialization: &initialization.Plan{Requirement: initialization.RetryRequired},
			},
			{
				ID:     "empty",
				Status: mcp.External,
			},
		}},
		Notices: []string{"Instructions at OTHER.md may overlap discovery."},
	}

	for _, width := range []int{80, 32} {
		var output bytes.Buffer
		view := newPresenter(&output, Terminal{Width: width}, "never", true)
		view.plan("plan", ".", "openlune/manifest.yaml", result)
		actual := output.String()

		if strings.ContainsAny(actual, "\x1b\u202e") {
			t.Fatalf("controls survived review: %q", actual)
		}

		joined := strings.Join(strings.Fields(actual), " ")

		for _, want := range []string{"Tool access: none requested", "Server exposure: none", "client defaults", "custom-model", "high", "command discovery", "--retry-init", "OTHER.md", "all advertised tools"} {
			if !strings.Contains(joined, want) {
				t.Fatalf("missing %q: %s", want, actual)
			}
		}

		// Keep the overview within the terminal. The copyable next
		// command keeps its established unbroken suggestion contract.
		tree, _, _ := strings.Cut(actual, "Next: ")

		for _, line := range strings.Split(tree, "\n") {
			if ansi.StringWidth(line) > width {
				t.Fatalf("line exceeds %d columns: %q", width, line)
			}
		}
	}
}

func TestInitializerOverviewStates(t *testing.T) {
	for _, test := range []struct {
		requirement initialization.Requirement
		decision    initialization.Decision
		want        string
	}{
		{
			requirement: initialization.Fresh,
			want:        "will run",
		},
		{
			requirement: initialization.Unchanged,
			want:        "reuse previous success",
		},
		{
			requirement: initialization.RetryRequired,
			want:        "retry required: --retry-init index",
		},
		{
			requirement: initialization.RerunRequired,
			want:        "rerun required: --rerun-init index",
		},
		{
			requirement: initialization.Unchanged,
			decision:    initialization.Rerun,
			want:        "will rerun (explicitly requested)",
		},
		{
			requirement: initialization.RetryRequired,
			decision:    initialization.Retry,
			want:        "will retry (explicitly requested)",
		},
		{want: "preparation pending"},
	} {
		if actual := initializerStatus("index", &initialization.Plan{
			Requirement: test.requirement,
			Decision:    test.decision,
		}); actual != test.want {
			t.Fatalf("got %q, want %q", actual, test.want)
		}
	}
}

func TestEnvironmentShowsOnlyExplicitAgentSettings(t *testing.T) {
	for _, test := range []struct {
		name   string
		model  adapter.Setting
		effort adapter.Setting
		want   []string
		hidden []string
	}{
		{
			name:   "inherited",
			model:  adapter.Setting{Inherited: true},
			effort: adapter.Setting{Inherited: true},
			hidden: []string{"Model:", "Effort:"},
		},
		{
			name:   "model only",
			model:  adapter.Setting{Value: "custom"},
			effort: adapter.Setting{Inherited: true},
			want:   []string{`Model: "custom"`},
			hidden: []string{"Effort:"},
		},
		{
			name:   "effort only",
			model:  adapter.Setting{Inherited: true},
			effort: adapter.Setting{Value: "high"},
			want:   []string{`Effort: "high"`},
			hidden: []string{"Model:"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			view := newPresenter(&output, Terminal{}, "never", true)
			view.environment(planning.Result{
				Compilation: adapter.Compilation{
					Agents: map[string]adapter.AgentCompilation{
						"reviewer": {
							Model:        test.model,
							Effort:       test.effort,
							Capabilities: adapter.CapabilityMapping{Inherited: true},
						},
					},
				},
			})

			for _, want := range append(test.want, "Tool access: client defaults") {
				if !strings.Contains(output.String(), want) {
					t.Fatalf("missing %q: %s", want, &output)
				}
			}

			for _, hidden := range test.hidden {
				if strings.Contains(output.String(), hidden) {
					t.Fatalf("inherited setting %q leaked: %s", hidden, &output)
				}
			}
		})
	}
}
