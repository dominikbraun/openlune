package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/spec"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func agentResource(id string) spec.Resource {
	return spec.Resource{
		Kind: spec.AgentKind,
		ID:   id,
	}
}

func review(result planning.Result, terminal Terminal, details bool) string {
	var output bytes.Buffer
	view := newPresenter(&output, terminal, "never", true)
	view.details = details
	view.plan("plan", ".", "openlune/manifest.yaml", result)

	return output.String()
}

// words reads a review as running text, without layout or the tree's stem.
func words(text string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(text, "│", " ")), " ")
}

func TestReviewPreservesChoicesAndEscapesAtNarrowWidth(t *testing.T) {
	environment := "日本語" + strings.Repeat("a", 45)
	result := planning.Result{
		ResourceActions: map[spec.Resource]string{
			agentResource("empty"):     "create",
			agentResource("inherited"): "update",
			agentResource("native"):    "create",
		},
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
				ID:            "empty",
				Status:        mcp.External,
				LaunchChanged: true,
				Launch: &provision.LaunchSpec{
					Command:     "server",
					Environment: map[string]string{"VALUE": environment},
				},
			},
		}},
	}

	for _, width := range []int{80, 32} {
		actual := review(result, Terminal{Width: width}, false)

		if strings.ContainsAny(actual, "\x1b\u202e") {
			t.Fatalf("controls survived review: %q", actual)
		}

		if width == 80 && !strings.Contains(actual, `native tools  Read(C:\\work\\*)`) {
			t.Fatalf("native selector was escaped more than once: %s", actual)
		}

		for _, want := range []string{"tools none", "custom-model", "high", "--retry-init"} {
			if !strings.Contains(words(actual), want) {
				t.Fatalf("missing %q: %s", want, actual)
			}
		}

		if !strings.Contains(strings.ReplaceAll(words(actual), " ", ""), environment) {
			t.Fatalf("wrapping dropped part of a value: %s", actual)
		}

		if strings.Contains(actual, "client default") {
			t.Fatalf("review listed choices the manifest leaves to the client: %s", actual)
		}

		// The copyable next command stays unbroken; everything above it fits.
		listing, _, _ := strings.Cut(actual, "Next: ")

		for _, line := range strings.Split(listing, "\n") {
			if ansi.StringWidth(line) > width {
				t.Fatalf("line exceeds %d columns: %q", width, line)
			}
		}
	}
}

func TestUnchangedResourcesCollapseUntilDetails(t *testing.T) {
	result := planning.Result{
		ResourceActions: map[spec.Resource]string{agentResource("changed"): "update"},
		Compilation: adapter.Compilation{
			Agents: map[string]adapter.AgentCompilation{
				"changed": {
					Description:  "Changed description.",
					Capabilities: adapter.CapabilityMapping{Inherited: true},
				},
				"settled": {
					Description:  "Settled description.",
					Capabilities: adapter.CapabilityMapping{Requested: []spec.Capability{"files.read"}},
				},
			},
			Deviations: []adapter.Deviation{{
				Resource: agentResource("settled"),
				Message:  "accepted earlier",
			}},
		},
		Notices: []string{"Instructions at OTHER.md belong to another client."},
	}

	compact := review(result, Terminal{}, false)

	for _, hidden := range []string{"Settled description.", "read files", "OTHER.md"} {
		if strings.Contains(compact, hidden) {
			t.Fatalf("default review repeated unchanged detail %q: %s", hidden, compact)
		}
	}

	for _, want := range []string{"Changed description.", "Agent settled", "Accepted deviation: accepted earlier", "1 to update · 1 unchanged"} {
		if !strings.Contains(compact, want) {
			t.Fatalf("default review omitted %q: %s", want, compact)
		}
	}

	detailed := review(result, Terminal{}, true)

	for _, want := range []string{"Settled description.", "files.read", "client default", "OTHER.md"} {
		if !strings.Contains(detailed, want) {
			t.Fatalf("detailed review omitted %q: %s", want, detailed)
		}
	}
}

func TestServerDisclosuresAreReviewedWithTheChangedServer(t *testing.T) {
	resource := spec.Resource{
		Kind: spec.MCPKind,
		ID:   "tracker",
	}
	result := planning.Result{
		ResourceActions: map[spec.Resource]string{resource: "create"},
		Compilation: adapter.Compilation{MCP: map[string]adapter.MCPCompilation{"tracker": {
			NativeName:  "tracker",
			Inherited:   true,
			Disclosures: []string{"Set TRACKER_TOKEN in the environment the client is launched from."},
		}}},
		MCP: mcp.Plan{Servers: []mcp.ServerPlan{{
			ID:      "tracker",
			URL:     "https://mcp.example.com/mcp",
			Headers: map[string]string{"X-Workspace": "acme"},
			HeadersFrom: map[string]spec.HeaderTemplate{"Authorization": {
				{Literal: "Bearer "},
				{Variable: "TRACKER_TOKEN"},
			}},
			Status: mcp.HTTP,
		}}},
	}

	text := words(review(result, Terminal{}, false))
	for _, want := range []string{
		"! Set TRACKER_TOKEN in the environment the client is launched from.",
		`header X-Workspace="acme"`,
		`header from Authorization="Bearer ${env:TRACKER_TOKEN}"`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("changed server omitted %q: %s", want, text)
		}
	}

	result.ResourceActions = nil

	if text := review(result, Terminal{}, false); strings.Contains(text, "TRACKER_TOKEN") {
		t.Fatalf("unchanged server repeated its disclosure: %s", text)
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
			want:        "failed last time; pass --retry-init index",
		},
		{
			requirement: initialization.RerunRequired,
			want:        "inputs changed; pass --rerun-init index",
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
		{want: "checked after installation"},
	} {
		if actual := initializerStatus("index", &initialization.Plan{
			Requirement: test.requirement,
			Decision:    test.decision,
		}); actual != test.want {
			t.Fatalf("got %q, want %q", actual, test.want)
		}
	}
}

func TestLaunchOnlyChangesRemainVisibleWithoutReinstallation(t *testing.T) {
	recipe := &provision.Recipe{Tools: []mise.ToolRequirement{{
		Tool:           "python",
		VersionRequest: "3.13",
	}}}

	for _, test := range []struct {
		name   string
		server mcp.ServerPlan
		want   []string
	}{
		{
			name: "changed launch",
			server: mcp.ServerPlan{
				LaunchChanged: true,
				Launch: &provision.LaunchSpec{
					Command:     "server-command",
					Arguments:   []string{"--literal", "a b", "${value}", ""},
					Environment: map[string]string{"INDEX_MODE": "", "LITERAL": "$(untouched)"},
				},
			},
			want: []string{`command server-command --literal "a b" "${value}" ""`, `INDEX_MODE=""`, `LITERAL="$(untouched)"`},
		},
		{
			name: "pending command discovery",
			server: mcp.ServerPlan{
				LaunchPending: true,
				Launch:        &provision.LaunchSpec{Command: "new-command"},
			},
			want: []string{"find the command in the existing installation", "nothing is reinstalled", "command new-command"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.server.ID = "index"
			test.server.Status = mcp.Reuse
			test.server.Recipe = recipe
			actual := words(review(planning.Result{MCP: mcp.Plan{Servers: []mcp.ServerPlan{test.server}}}, Terminal{Width: 120}, false))

			for _, want := range append(test.want, "~ MCP server index", "1 to update") {
				if !strings.Contains(actual, want) {
					t.Fatalf("review hid %q: %s", want, actual)
				}
			}

			if strings.Contains(actual, "python") || strings.Contains(actual, "init") {
				t.Fatalf("launch-only review claims installation or initialization: %s", actual)
			}
		})
	}
}

func TestInstallEnvironmentIsReviewedWithReinstallation(t *testing.T) {
	recipe := &provision.Recipe{
		Tools: []mise.ToolRequirement{{
			Tool:           "npm:@acme/internal-mcp",
			VersionRequest: "2.1.0",
		}},
		Environment:     map[string]string{"NPM_CONFIG_REGISTRY": "https://npm.example.test"},
		EnvironmentFrom: map[string]spec.EnvironmentSources{"NPM_TOKEN": {"env:ACME_NPM_TOKEN", "secret:acme-npm"}},
	}
	server := mcp.ServerPlan{
		ID:     "internal",
		Status: mcp.Install,
		Recipe: recipe,
		Launch: &provision.LaunchSpec{Command: "internal-mcp"},
	}
	installed := []string{`install env NPM_CONFIG_REGISTRY="https://npm.example.test"`, "install env from NPM_TOKEN ← env:ACME_NPM_TOKEN → secret:acme-npm"}

	actual := words(review(planning.Result{MCP: mcp.Plan{Servers: []mcp.ServerPlan{server}}}, Terminal{Width: 120}, false))
	for _, want := range installed {
		if !strings.Contains(actual, want) {
			t.Fatalf("installation review hid %q: %s", want, actual)
		}
	}

	server.Status = mcp.Reuse
	actual = words(review(planning.Result{MCP: mcp.Plan{Servers: []mcp.ServerPlan{server}}}, Terminal{Width: 120}, false))
	if strings.Contains(actual, "NPM_") {
		t.Fatalf("reused installation repeated its environment: %s", actual)
	}

	actual = words(review(planning.Result{MCP: mcp.Plan{Servers: []mcp.ServerPlan{server}}}, Terminal{Width: 120}, true))
	if !strings.Contains(actual, `installed env NPM_CONFIG_REGISTRY="https://npm.example.test"`) || !strings.Contains(actual, "installed env from NPM_TOKEN ←") {
		t.Fatalf("detailed review hid the installation environment: %s", actual)
	}
}

func TestTreeKeepsStemAndStyleAcrossWrappedLines(t *testing.T) {
	deviation := "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda"
	inherited := adapter.Setting{Inherited: true}
	result := planning.Result{
		ResourceActions: map[spec.Resource]string{
			agentResource("first"):  "create",
			agentResource("second"): "create",
		},
		Compilation: adapter.Compilation{
			Agents: map[string]adapter.AgentCompilation{
				"first": {
					Capabilities: adapter.CapabilityMapping{Inherited: true},
					Model:        inherited,
					Effort:       inherited,
				},
				"second": {
					Capabilities: adapter.CapabilityMapping{Requested: []spec.Capability{"files.read"}},
					Model:        inherited,
					Effort:       inherited,
				},
			},
			Deviations: []adapter.Deviation{{
				Resource: agentResource("first"),
				Message:  deviation,
			}},
		},
	}
	result.UnacceptedDeviations = result.Compilation.Deviations

	var output bytes.Buffer
	view := newPresenter(&output, Terminal{Width: 40}, "always", false)
	view.plan("plan", ".", "openlune/manifest.yaml", result)
	// Blank lines separate the header, the tree and the summary.
	tree := strings.Split(output.String(), "\n\n")[1]
	lines := strings.Split(tree, "\n")
	wrapped := 0

	for index, line := range lines {
		plain := ansi.Strip(line)
		want := "  │    "

		switch index {
		case 0:
			want = "  ├─ + Agent first"
		case len(lines) - 2:
			want = "  └─ + Agent second"
		case len(lines) - 1:
			want = "       tools  read files"
		}

		if !strings.HasPrefix(plain, want) {
			t.Fatalf("line %d = %q, want prefix %q in:\n%s", index, plain, want, ansi.Strip(tree))
		}

		if index != 0 && index < len(lines)-2 {
			wrapped++

			if !strings.Contains(line, "\x1b[33m") || !strings.HasSuffix(line, "\x1b[m") {
				t.Fatalf("wrapped deviation line lost its style: %q", line)
			}
		}
	}

	if wrapped < 2 || !strings.Contains(words(ansi.Strip(tree)), deviation) {
		t.Fatalf("deviation did not wrap intact: %s", ansi.Strip(tree))
	}
}

func TestReviewShowsInstructionScopeAndUnexpressedEntries(t *testing.T) {
	frontend := spec.Resource{
		Kind: spec.InstructionsKind,
		ID:   "frontend",
	}
	deviation := adapter.Deviation{
		Resource: frontend,
		Message:  "Codex cannot scope instructions to path patterns; these instructions are not applied.",
	}
	result := planning.Result{
		Compilation: adapter.Compilation{
			Instructions: map[string]adapter.InstructionsCompilation{"frontend": {Paths: []string{"web/**", "src/*.{ts,tsx}"}}},
			Deviations:   []adapter.Deviation{deviation},
		},
		UnacceptedDeviations: []adapter.Deviation{deviation},
	}
	var output bytes.Buffer

	view := newPresenter(&output, Terminal{}, "never", true)
	view.details = true
	view.plan("plan", ".", "openlune/manifest.yaml", result)

	review := words(output.String())

	for _, want := range []string{"Instructions frontend", `paths ["web/**","src/*.{ts,tsx}"]`, "Deviation: " + deviation.Message} {
		if !strings.Contains(review, want) {
			t.Fatalf("review lacks %q:\n%s", want, output.String())
		}
	}
}

func TestReviewColorPreservesPlainText(t *testing.T) {
	instructions := spec.Resource{
		Kind: spec.InstructionsKind,
		ID:   "project",
	}
	result := planning.Result{
		ResourceActions: map[spec.Resource]string{
			instructions:              "create",
			agentResource("reviewer"): "update",
		},
		Compilation: adapter.Compilation{
			Files:        []artifact.File{{Resource: instructions}},
			Instructions: map[string]adapter.InstructionsCompilation{"project": {}},
			Agents: map[string]adapter.AgentCompilation{"reviewer": {
				NativeName:   "Review café\x1b[2J\u202e",
				Description:  "Review 日本語 and literal \\n safely.",
				Capabilities: adapter.CapabilityMapping{Inherited: true},
				Model:        adapter.Setting{Inherited: true},
				Effort:       adapter.Setting{Inherited: true},
			}},
			MCP: map[string]adapter.MCPCompilation{
				"reuse":   {Inherited: true},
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
				ID:                  "install",
				ConfigurationAction: "create",
				Status:              mcp.Install,
				Recipe:              &provision.Recipe{},
			},
		}},
	}

	for _, width := range []int{80, 32} {
		for _, details := range []bool{false, true} {
			var colored, plain bytes.Buffer
			terminal := Terminal{
				IsTerminal: true,
				Width:      width,
				Profile:    colorprofile.TrueColor,
			}

			coloredView := newPresenter(&colored, terminal, "auto", false)
			plainView := newPresenter(&plain, terminal, "auto", true)
			coloredView.details, plainView.details = details, details
			coloredView.plan("apply", ".", "openlune/manifest.yaml", result)
			plainView.plan("apply", ".", "openlune/manifest.yaml", result)
			actual := colored.String()

			if !strings.Contains(actual, "\x1b[") || ansi.Strip(actual) != plain.String() {
				t.Fatalf("width %d details %v changed text under color:\ncolored: %q\nplain: %q", width, details, ansi.Strip(actual), plain.String())
			}

			if strings.Contains(actual, "\x1b[2J") || strings.ContainsRune(actual, '\u202e') {
				t.Fatalf("declaration controls survived styling: %q", actual)
			}

			for _, line := range strings.Split(plain.String(), "\n") {
				if ansi.StringWidth(line) > width {
					t.Fatalf("%d-column review exceeded width: %q", width, line)
				}
			}
		}
	}
}

// A plan without resource changes still has to say why apply is the next step.
func TestPlanExplainsApplyWithoutResourceChanges(t *testing.T) {
	deviation := adapter.Deviation{
		Resource: spec.Resource{
			Kind: spec.InstructionsKind,
			ID:   "project",
		},
		Message: "Codex cannot scope instructions to path patterns; these instructions are not applied.",
	}
	declared := adapter.Compilation{Instructions: map[string]adapter.InstructionsCompilation{"project": {}}}
	deviating := declared
	deviating.Deviations = []adapter.Deviation{deviation}

	for _, test := range []struct {
		name   string
		result planning.Result
		want   string
	}{
		{
			name: "first use of a client",
			result: planning.Result{
				Client:           client.Codex,
				Compilation:      declared,
				OwnershipChanged: true,
			},
			want: "No resource changes; apply only records that Codex is set up here.",
		},
		{
			name: "new deviation",
			result: planning.Result{
				Client:               client.Codex,
				Compilation:          deviating,
				UnacceptedDeviations: []adapter.Deviation{deviation},
			},
			want: "No resource changes; apply asks you to accept the deviations above.",
		},
		{
			name: "empty manifest",
			result: planning.Result{
				Client:           client.Codex,
				OwnershipChanged: true,
			},
			want: "The manifest declares no resources; apply only records that Codex is set up here.",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer

			view := newPresenter(&output, Terminal{Width: 200}, "never", true)
			view.plan("plan", ".", "openlune/manifest.yaml", test.result)

			if !strings.Contains(output.String(), test.want) || !strings.Contains(output.String(), "Next: openlune apply") {
				t.Fatalf("plan lacks %q or the next step:\n%s", test.want, output.String())
			}
		})
	}
}
