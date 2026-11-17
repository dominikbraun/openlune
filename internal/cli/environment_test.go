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
				"native": {
					Capabilities: adapter.CapabilityMapping{Requested: []spec.Capability{}},
					NativeTools:  []string{`Read(C:\work\*)`},
					Model:        adapter.Setting{Inherited: true},
					Effort:       adapter.Setting{Inherited: true},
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
				Status:         mcp.Install,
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

		if width == 80 && !strings.Contains(actual, `Native additions: Read(C:\\work\\*)`) {
			t.Fatalf("native selector was escaped more than once: %s", actual)
		}

		joined := strings.Join(strings.Fields(actual), " ")

		for _, want := range []string{"none requested", "client defaults", "custom-model", "high", "command discovery", "--retry-init", "OTHER.md", "all advertised tools"} {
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

func TestEnvironmentShowsOnlyConfiguredModelAndEffort(t *testing.T) {
	for _, test := range []struct {
		name   string
		model  adapter.Setting
		effort adapter.Setting
		want   string
		hidden string
	}{
		{
			name:   "inherited",
			model:  adapter.Setting{Inherited: true},
			effort: adapter.Setting{Inherited: true},
			want:   "Tool access: client defaults",
			hidden: "inherited",
		},
		{
			name:   "model only",
			model:  adapter.Setting{Value: "chosen-model"},
			effort: adapter.Setting{Inherited: true},
			want:   "Model: chosen-model",
			hidden: "Effort:",
		},
		{
			name:   "effort only",
			model:  adapter.Setting{Inherited: true},
			effort: adapter.Setting{Value: "high"},
			want:   "Effort: high",
			hidden: "Model:",
		},
		{
			name:   "both configured",
			model:  adapter.Setting{Value: "chosen-model"},
			effort: adapter.Setting{Value: "high"},
			want:   "Model: chosen-model · Effort: high",
			hidden: "inherited",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			view := newPresenter(&output, Terminal{Width: 100}, "never", true)
			view.environment(planning.Result{
				Compilation: adapter.Compilation{
					Agents: map[string]adapter.AgentCompilation{"reviewer": {
						Model:        test.model,
						Effort:       test.effort,
						Capabilities: adapter.CapabilityMapping{Inherited: true},
					}},
				},
			})

			if !strings.Contains(output.String(), test.want) || strings.Contains(output.String(), test.hidden) {
				t.Fatalf("want %q without %q: %s", test.want, test.hidden, &output)
			}
		})
	}
}

func TestReusedInstallationLaunchChangesRemainVisible(t *testing.T) {
	for _, changed := range []bool{false, true} {
		result := planning.Result{MCP: mcp.Plan{Servers: []mcp.ServerPlan{{
			ID:                  "index",
			Status:              mcp.Reuse,
			ConfigurationAction: "update",
			LaunchChanged:       changed,
			Launch: &provision.LaunchSpec{
				Command:     "server-command",
				Arguments:   []string{"--literal", "a b", "${value}", ""},
				Environment: map[string]string{"INDEX_MODE": "", "LITERAL": "$(untouched)"},
			},
		}}}}
		var output bytes.Buffer
		view := newPresenter(&output, Terminal{Width: 120}, "never", true)
		view.preparation(result)

		if !changed {
			if output.Len() != 0 {
				t.Fatalf("initializer-only binding change repeated launch review: %s", &output)
			}
			continue
		}

		for _, want := range []string{`Command       server-command --literal "a b" "${value}" ""`, `INDEX_MODE=""`, `LITERAL="$(untouched)"`} {
			if !strings.Contains(strings.Join(strings.Fields(output.String()), " "), strings.Join(strings.Fields(want), " ")) {
				t.Fatalf("reused installation hid launch setting %q: %s", want, &output)
			}
		}
		if strings.Contains(output.String(), "download") || strings.Contains(output.String(), "Install:") {
			t.Fatalf("launch-only review claims installation: %s", &output)
		}
	}
}

func TestPendingLaunchDiscoveryShowsWorkWithoutReinstallation(t *testing.T) {
	result := planning.Result{MCP: mcp.Plan{Servers: []mcp.ServerPlan{{
		ID:            "index",
		Status:        mcp.Reuse,
		LaunchPending: true,
		Launch:        &provision.LaunchSpec{Command: "new-command"},
	}}}}
	var output bytes.Buffer
	view := newPresenter(&output, Terminal{Width: 120}, "never", true)
	view.preparation(result)
	for _, want := range []string{"discover launch command", "tools are reused", "Command new-command"} {
		if !strings.Contains(strings.Join(strings.Fields(output.String()), " "), strings.Join(strings.Fields(want), " ")) {
			t.Fatalf("pending discovery omitted %q: %s", want, &output)
		}
	}
	if strings.Contains(output.String(), "download") {
		t.Fatalf("discovery claims package installation: %s", &output)
	}
}

func TestManagedLaunchReversionShowsDesiredSettingsInBothViews(t *testing.T) {
	for _, argument := range []string{"--changed", "--original"} {
		for _, details := range []bool{false, true} {
			result := planning.Result{MCP: mcp.Plan{Servers: []mcp.ServerPlan{{
				ID:            "index",
				Status:        mcp.Reuse,
				LaunchChanged: true,
				Launch: &provision.LaunchSpec{
					Command:     "index-server",
					Arguments:   []string{argument},
					Environment: map[string]string{"MODE": argument},
				},
			}}}}
			var output bytes.Buffer
			view := newPresenter(&output, Terminal{Width: 120}, "never", true)
			if details {
				view.technicalReview(result)
			} else {
				view.preparation(result)
			}
			for _, want := range []string{"index-server", argument, "MODE"} {
				if !strings.Contains(strings.Join(strings.Fields(output.String()), " "), strings.Join(strings.Fields(want), " ")) {
					t.Fatalf("details=%v hid desired reversion setting %q: %s", details, want, &output)
				}
			}
			if strings.Contains(output.String(), "Install:") || strings.Contains(output.String(), "Init command") || !details && strings.Contains(output.String(), "download") {
				t.Fatalf("details=%v claims unnecessary preparation: %s", details, &output)
			}
		}
	}
}
