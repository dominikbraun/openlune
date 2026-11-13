package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/spec"
)

func TestEnvironmentSemanticStylesPreservePlainText(t *testing.T) {
	instructions := spec.Resource{Kind: spec.InstructionsKind}
	agent := spec.Resource{
		Kind: spec.AgentKind,
		ID:   "reviewer",
	}

	result := planning.Result{
		ResourceActions: map[spec.Resource]string{
			instructions: "create",
			agent:        "update",
		},
		Compilation: adapter.Compilation{
			Files: []artifact.File{{Resource: instructions}},
			Agents: map[string]adapter.AgentCompilation{"reviewer": {
				NativeName:   "Review café\x1b[2J\u202e",
				Description:  "Review 日本語 and literal \\n safely.",
				Capabilities: adapter.CapabilityMapping{Inherited: true},
				Model:        adapter.Setting{Inherited: true},
				Effort:       adapter.Setting{Inherited: true},
			}},
			MCP: map[string]adapter.MCPCompilation{
				"reuse":   {Inherited: true},
				"pending": {Inherited: true},
				"install": {Inherited: true},
			},
		},
		MCP: mcp.Plan{Servers: []mcp.ServerPlan{
			{
				ID:     "reuse",
				Status: mcp.Reuse,
				Initialization: &initialization.Plan{
					Requirement: initialization.Unchanged,
					Inputs:      &initialization.Inputs{},
				},
			},
			{
				ID:                  "pending",
				ConfigurationAction: "update",
				Status:              mcp.Unresolved,
				Recipe:              &provision.Recipe{},
			},
			{
				ID:                  "install",
				ConfigurationAction: "create",
				Status:              mcp.Install,
				Recipe:              &provision.Recipe{},
			},
		}},
	}

	for _, width := range []int{80, 32} {
		for _, command := range []string{"plan", "apply"} {
			var colored, plain bytes.Buffer
			terminal := Terminal{
				IsTerminal: true,
				Width:      width,
				Profile:    colorprofile.TrueColor,
			}

			coloredView := newPresenter(&colored, terminal, "auto", false)
			plainView := newPresenter(&plain, terminal, "auto", true)
			coloredView.plan(command, ".", "openlune/manifest.yaml", result)
			plainView.plan(command, ".", "openlune/manifest.yaml", result)
			actual := colored.String()

			if ansi.Strip(actual) != plain.String() {
				t.Fatalf("%s width %d changed text under color:\ncolored: %q\nplain: %q", command, width, ansi.Strip(actual), plain.String())
			}

			if strings.Contains(actual, "\x1b[2J") || strings.ContainsRune(actual, '\u202e') {
				t.Fatalf("declaration controls survived styling: %q", actual)
			}

			for _, styled := range []string{
				coloredView.styled(coloredView.accent, "reuse"),
				coloredView.styled(coloredView.muted, "unchanged"),
				coloredView.styled(coloredView.success, "add"),
				coloredView.styled(coloredView.warning, "update"),
				coloredView.styled(coloredView.muted, "Preparation: "),
			} {
				if !strings.Contains(actual, styled) {
					t.Fatalf("missing semantic span %q: %q", styled, actual)
				}
			}

			if width == 80 {
				for _, styled := range []string{
					coloredView.styled(coloredView.accent, terminalText("Review café\x1b[2J\u202e (reviewer)")),
					coloredView.styled(coloredView.success, "existing installation checked; reuse"),
					coloredView.styled(coloredView.success, "reuse previous success"),
					coloredView.styled(coloredView.warning, "install locked dependencies"),
				} {
					if !strings.Contains(actual, styled) {
						t.Fatalf("missing semantic span %q: %q", styled, actual)
					}
				}
			}

			overview, _, _ := strings.Cut(ansi.Strip(actual), "\nPrepare MCP")

			for _, line := range strings.Split(overview, "\n") {
				if ansi.StringWidth(line) > width {
					t.Fatalf("%d-column overview exceeded width: %q", width, line)
				}
			}
		}
	}
}

func TestStatusFieldsAndDiagnosticsKeepColorPolicy(t *testing.T) {
	for _, test := range []struct {
		name     string
		terminal Terminal
		mode     string
		plain    bool
		colored  bool
	}{
		{
			name: "terminal",
			terminal: Terminal{
				IsTerminal: true,
				Profile:    colorprofile.TrueColor,
			},
			mode:    "auto",
			colored: true,
		},
		{
			name: "redirected",
			mode: "auto",
		},
		{
			name:    "forced redirected",
			mode:    "always",
			colored: true,
		},
		{
			name: "never",
			terminal: Terminal{
				IsTerminal: true,
				Profile:    colorprofile.TrueColor,
			},
			mode: "never",
		},
		{
			name:  "plain overrides forced",
			mode:  "always",
			plain: true,
		},
		{
			name: "automatic color disabled",
			terminal: Terminal{
				IsTerminal: true,
				Profile:    colorprofile.ASCII,
			},
			mode: "auto",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			view := newPresenter(&output, test.terminal, test.mode, test.plain)
			view.styledField("Status", string(mcp.Reuse), view.preparationStyle(mcp.Reuse))
			view.problem("missing prerequisite\x1b[2J")
			view.note("review needed")
			view.outcome("Configuration applied.")
			actual := output.String()

			if strings.Contains(actual, "\x1b[") != test.colored {
				t.Fatalf("unexpected color policy: %q", actual)
			}

			if test.colored {
				for _, span := range []string{
					view.styled(view.success, string(mcp.Reuse)),
					view.styled(view.failure, "! "),
					view.styled(view.warning, "! "),
					view.styled(view.success, "Configuration applied."),
				} {
					if !strings.Contains(actual, span) {
						t.Fatalf("missing status style %q: %q", span, actual)
					}
				}
			}

			if strings.Contains(actual, "\x1b[2J") || !strings.Contains(ansi.Strip(actual), `missing prerequisite\x1b[2J`) {
				t.Fatalf("unsafe failure text: %q", actual)
			}
		})
	}
}
