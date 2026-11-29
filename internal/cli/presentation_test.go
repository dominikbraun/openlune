package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/application"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func TestPlanNextNamesNonDefaultArguments(t *testing.T) {
	for _, test := range []struct {
		directory    string
		manifestPath string
		want         string
	}{
		{
			want: "Next: openlune apply",
		},
		{
			directory:    ".",
			manifestPath: "openlune/manifest.yaml",
			want:         "Next: openlune apply",
		},
		{
			directory:    "../project",
			manifestPath: "custom/manifest.yaml",
			want:         "Next: openlune apply --directory ../project --manifest custom/manifest.yaml",
		},
		{
			manifestPath: "team's config/manifest.yaml",
			want:         "Next: run openlune apply with the --manifest shown above, quoted for your shell.",
		},
		{
			directory:    "team\nproject",
			manifestPath: "custom/manifest.yaml",
			want:         "Next: run openlune apply with the --directory and --manifest shown above, quoted for your shell.",
		},
	} {
		var output bytes.Buffer
		view := newPresenter(&output, Terminal{}, "never", true)
		view.plan("plan", test.directory, test.manifestPath, planning.Result{OwnershipChanged: true})
		// The hint sentence wraps with the terminal width; the command never does.
		_, next, found := strings.Cut(output.String(), "Next: ")
		if !found || "Next: "+strings.Join(strings.Fields(next), " ") != test.want {
			t.Fatalf("directory %q, manifest %q: %q", test.directory, test.manifestPath, output.String())
		}
	}
}

func TestPresentationColorPolicyAndSafeReview(t *testing.T) {
	for _, test := range []struct {
		name     string
		terminal Terminal
		mode     string
		plain    bool
		colored  bool
	}{
		{
			name: "redirected",
			mode: "auto",
		},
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
			name: "no color profile",
			terminal: Terminal{
				IsTerminal: true,
				Profile:    colorprofile.ASCII,
			},
			mode: "auto",
		},
		{
			name:    "forced color in pipe",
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
			name: "plain overrides forced color",
			terminal: Terminal{
				IsTerminal: true,
				Profile:    colorprofile.TrueColor,
			},
			mode:  "always",
			plain: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			view := newPresenter(&output, test.terminal, test.mode, test.plain)
			view.details = true
			view.plan("plan", "", "openlune/manifest.yaml", planning.Result{
				Client:  client.ClaudeCode,
				Notices: []string{"warning\x1b[2J\u202e"},
				Compilation: adapter.Compilation{
					Agents: map[string]adapter.AgentCompilation{
						"reviewer": {
							Capabilities: adapter.CapabilityMapping{Requested: []spec.Capability{}},
							Skills:       []string{},
							MCP:          []string{},
							Model:        adapter.Setting{Value: "unsafe\x1b[31m"},
							Effort:       adapter.Setting{Inherited: true},
						},
						"defaults": {Capabilities: adapter.CapabilityMapping{Inherited: true}},
						"writer": {
							Capabilities: adapter.CapabilityMapping{Inherited: true},
							Skills:       []string{"notes", "release"},
							MCP:          []string{"probe"},
						},
					},
				},
				Changes: []planning.Change{
					{
						File:   artifact.File{Path: "CLAUDE.md"},
						Action: "create",
						After:  state.Snapshot{Content: []byte("日本語\x1b[2J\nlast line")},
					},
				},
			})
			actual := output.String()

			if strings.Contains(actual, "\x1b[") != test.colored {
				t.Fatalf("unexpected color policy: %q", actual)
			}

			if strings.Contains(actual, "\x1b[2J") || strings.Contains(actual, "\u202e") {
				t.Fatalf("untrusted terminal controls survived styling: %q", actual)
			}

			plain := strings.Join(strings.Fields(ansi.Strip(actual)), " ")

			for _, want := range []string{"OpenLune plan · Claude Code", "tools none", "tools client defaults", "skills none", "skills client defaults", "skills notes, release", "mcp none", "mcp client defaults", "mcp probe", "effort client default", `warning\x1b[2J\u202e`, `+日本語\x1b[2J`, "+last line \\ No newline at end of file", "Next: openlune apply"} {
				if !strings.Contains(plain, want) {
					t.Fatalf("missing %q in %s", want, plain)
				}
			}

			if strings.Index(plain, "Agent defaults") > strings.Index(plain, "Agent reviewer") {
				t.Fatal("agent review order is unstable")
			}
		})
	}
}

func TestPlanNamesClientsLeftWithoutTheirLaunches(t *testing.T) {
	var output bytes.Buffer
	view := newPresenter(&output, Terminal{}, "never", true)
	view.plan("plan", "", "openlune/manifest.yaml", planning.Result{
		Client:     client.ClaudeCode,
		Unlaunched: []client.ID{client.Codex},
	})

	if !strings.Contains(output.String(), "! Codex still starts MCP servers through OpenLune") || !strings.Contains(output.String(), "apply Codex again") {
		t.Fatal("plan did not name the client left without its launches", output.String())
	}
}

func TestProgressLeavesHonestPermanentStatus(t *testing.T) {
	var output bytes.Buffer
	view := newPresenter(&output, Terminal{}, "auto", false)
	display := newProgressDisplay(context.Background(), view)
	event := application.ProvisioningProgress{
		ServerID:  "server\x1b[2J",
		Completed: 1,
		Total:     3,
	}
	display.observe(event)
	event.Done = true
	event.Err = errors.New("install failed")
	display.observe(event)
	display.close()

	actual := output.String()

	if strings.ContainsAny(actual, "\x1b\r") || strings.Contains(actual, "✓") || !strings.Contains(actual, "✗ Installing MCP server server\\x1b[2J failed") || !strings.Contains(actual, "(2 of 3)") {
		t.Fatal("failed operation produced misleading or animated output", actual)
	}
}

func TestProgressStopsRendererBeforeReturning(t *testing.T) {
	output := renderingOutput{rendered: make(chan struct{})}
	view := newPresenter(&output, Terminal{
		IsTerminal: true,
		Width:      72,
		Profile:    colorprofile.TrueColor,
	}, "auto", false)
	display := newProgressDisplay(context.Background(), view)
	defer display.close()
	event := application.ProvisioningProgress{
		ServerID: "reviewer",
		Total:    2,
	}
	display.observe(event)

	select {
	case <-output.rendered:
	case <-time.After(3 * time.Second):
		t.Fatal("progress did not render before the operation finished")
	}

	event.Completed = 1
	event.Done = true
	display.observe(event)
	display.close()
	fmtOutput := ansi.Strip(output.String())

	if !strings.Contains(fmtOutput, "Installing MCP server reviewer (1 of 2)") || !strings.HasSuffix(fmtOutput, "✓ Installed MCP server reviewer (1 of 2)\n") {
		t.Fatalf("renderer cleanup lost final status: %q", output.String())
	}

	// No terminal queries can consume the following confirmation answer.
	for _, query := range []string{"\x1b[6n", "\x1b]11;?", "\x1b[?2026$p"} {
		if strings.Contains(output.String(), query) {
			t.Fatalf("progress renderer sent an input-dependent query %q", query)
		}
	}
}

type renderingOutput struct {
	bytes.Buffer
	rendered chan struct{}
	once     sync.Once
}

func (w *renderingOutput) Write(content []byte) (int, error) {
	written, err := w.Buffer.Write(content)

	if bytes.Contains(content, []byte("Installing MCP server")) {
		w.once.Do(func() { close(w.rendered) })
	}

	return written, err
}
