package cli

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/manifest"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
)

// Terminal describes one output stream. The executable detects these values;
// rendering does not inspect process streams or environment variables. Zero
// values select plain, unanimated output with an 80-column layout.
type Terminal struct {
	IsTerminal bool
	Width      int
	Profile    colorprofile.Profile
}

type presenter struct {
	details  bool
	output   io.Writer
	terminal Terminal
	accent   lipgloss.Style
	muted    lipgloss.Style
	success  lipgloss.Style
	warning  lipgloss.Style
	failure  lipgloss.Style
}

func newPresenter(output io.Writer, terminal Terminal, colorMode string, plain bool) *presenter {
	if terminal.Width <= 0 {
		terminal.Width = 80
	}

	if !terminal.IsTerminal {
		terminal.Profile = colorprofile.NoTTY
	}

	switch colorMode {
	case "always":
		terminal.Profile = colorprofile.TrueColor
	case "never":
		terminal.Profile = colorprofile.ASCII
	}

	if plain {
		terminal.IsTerminal = false
		terminal.Profile = colorprofile.NoTTY
	}

	return &presenter{
		output: &colorprofile.Writer{
			Forward: output,
			Profile: terminal.Profile,
		},
		terminal: terminal,
		accent:   lipgloss.NewStyle().Foreground(lipgloss.Color("#8785DB")).Bold(true),
		muted:    lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
		success:  lipgloss.NewStyle().Foreground(lipgloss.Color("2")),
		warning:  lipgloss.NewStyle().Foreground(lipgloss.Color("3")),
		failure:  lipgloss.NewStyle().Foreground(lipgloss.Color("1")),
	}
}

func (p *presenter) styled(style lipgloss.Style, text string) string {
	if p.terminal.Profile <= colorprofile.ASCII {
		return text
	}

	return style.Render(text)
}

func (p *presenter) heading(command string) {
	fmt.Fprintln(p.output)
	fmt.Fprintln(p.output, p.styled(p.accent, "OpenLune")+"  /  "+strings.ToUpper(command))
	fmt.Fprintln(p.output)
}

func (p *presenter) section(title string) {
	width := min(p.terminal.Width, 80)
	rule := strings.Repeat("─", max(0, width-ansi.StringWidth(title)-2))
	fmt.Fprintln(p.output)
	fmt.Fprintln(p.output, p.styled(p.accent, title)+" "+p.styled(p.muted, rule))
}

func (p *presenter) field(label, value string) {
	p.styledField(label, value, lipgloss.NewStyle())
}

func (p *presenter) styledField(label, value string, style lipgloss.Style) {
	value = p.styled(style, terminalText(value))
	label = p.styled(p.muted, fmt.Sprintf("%-14s", label))

	if p.terminal.Width < 52 {
		fmt.Fprintln(p.output, "  "+label)
		fmt.Fprintln(p.output, ansi.Hardwrap("    "+value, max(1, p.terminal.Width), true))

		return
	}

	wrapped := ansi.Hardwrap(value, max(1, p.terminal.Width-16), true)
	fmt.Fprintln(p.output, "  "+label+strings.ReplaceAll(wrapped, "\n", "\n"+strings.Repeat(" ", 16)))
}

func (p *presenter) note(message string) {
	p.diagnostic(message, p.warning)
}

func (p *presenter) problem(message string) {
	p.diagnostic(message, p.failure)
}

func (p *presenter) diagnostic(message string, style lipgloss.Style) {
	wrapped := ansi.Wrap(terminalText(message), max(1, p.terminal.Width-2), "")
	fmt.Fprintln(p.output, p.styled(style, "! ")+strings.ReplaceAll(wrapped, "\n", "\n  "))
}

func (p *presenter) outcome(message string) {
	p.styledOutcome(message, p.success)
}

func (p *presenter) styledOutcome(message string, style lipgloss.Style) {
	fmt.Fprintln(p.output)
	fmt.Fprintln(p.output, p.styled(style, terminalText(message)))
}

func (p *presenter) technicalPlan(command, directory, manifestPath string, result planning.Result) {
	p.heading(command)
	if directory != "" && directory != "." {
		p.field("Directory", directory)
	}

	p.field("Client", string(result.Client))
	p.field("Manifest", manifestPath)
	p.field("Adapter", result.Compilation.Identity.AdapterVersion)

	p.technicalReview(result)

	if command == "plan" {
		p.next(directory, manifestPath)
	}
}

func (p *presenter) technicalReview(result planning.Result) {
	if len(result.Compilation.Disclosures) != 0 {
		p.section("Review")

		for _, disclosure := range result.Compilation.Disclosures {
			p.note(disclosure)
		}
	}

	for _, server := range result.MCP.Servers {
		p.section("MCP " + terminalText(server.ID))
		p.styledField("Status", string(server.Status), p.preparationStyle(server.Status))
		exposure := result.Compilation.MCP[server.ID]
		tools := "all advertised tools (inherited; future tools included)"

		if !exposure.Inherited {
			tools = jsonText(exposure.Tools)
		}

		p.field("Native name", exposure.NativeName)
		p.field("Exposure", tools)
		p.field("Agent access", "separate from server exposure")

		if server.URL != "" {
			p.field("URL", server.URL)
		}

		if server.Recipe != nil {
			for _, tool := range server.Recipe.Tools {
				p.field("Mise tool", tool.Tool+" @ "+tool.VersionRequest)
			}
		}

		if server.LaunchPending {
			p.field("Launch preparation", "command discovery in existing installation; tools are reused")
		}

		if server.Launch != nil {
			p.field("Command", server.Launch.Command)
			p.field("Arguments", jsonText(server.Launch.Arguments))
			p.field("Environment", jsonText(server.Launch.Environment))
			p.declaredEnvironmentSources(server.EnvironmentFrom)
		}

		if server.Installation != nil {
			p.field("Host", server.Installation.Platform)
			p.field("Mise version", server.Installation.MiseVersion)
			p.note("Mise resolves requested versions during installation. Existing valid local installations are reused without upgrading.")
		}

		if initializer := server.Initialization; initializer != nil {
			status := string(initializer.Requirement)
			if initializer.Inputs == nil {
				status = "pending command discovery after installation"
			}

			p.styledField("Initialize", status, p.initializationStyle(initializer))
			p.field("Init command", initializer.Declaration.Command)
			p.field("Init args", jsonText(initializer.Declaration.Arguments))
			p.field("Init env", jsonText(initializer.Declaration.Environment))
			if initializer.Decision != "" {
				p.field("Init decision", string(initializer.Decision))
			}

			if initializer.Inputs != nil {
				digest, _ := initializer.Inputs.Digest()
				p.field("Init path", initializer.Inputs.Executable)
				p.field("Init root", initializer.Inputs.RepositoryRoot)
				p.field("Init inputs", digest)
				if initializer.Inputs.InstallationID != "" {
					p.field("Init installation", initializer.Inputs.InstallationID)
					p.field("Init context", jsonText(initializer.Inputs.Environment))
				} else {
					p.field("Init context", "apply process environment, then server env, then init env; reuse tracks declared overrides and selected executable")
					p.note("Inherited environment changes alone do not require rerun. Use --rerun-init " + server.ID + " when they matter to initialization; all effective values are rechecked during this apply.")
				}
			}

			if initializer.Before.Exists {
				attempt, err := initialization.DecodeAttempt(initializer.Before.Content)
				if err == nil && attempt.FormatVersion == 1 {
					p.note("Legacy initialization success is reusable only when its complete original inputs still match. Approved reuse upgrades the attempt without execution; otherwise explicit rerun is required. Failed or interrupted attempts require retry.")
				}
			}

			p.note("Initialization runs directly from the repository root with EOF input before configuration publication. It may change repository or external files; effects remain after failure. Repository and executable contents are not audited for reuse.")
		}
	}

	if slices.ContainsFunc(result.MCP.Servers, func(server mcp.ServerPlan) bool { return server.Status == mcp.Install }) {
		p.note("MCP preparation may download mise and contact registries. Installation can run third-party code. Changes made during installation are not undone if apply fails. Configuration is published afterward.")
	}

	ids := make([]string, 0, len(result.Compilation.Agents))

	for id := range result.Compilation.Agents {
		ids = append(ids, id)
	}

	slices.Sort(ids)

	for _, id := range ids {
		agent := result.Compilation.Agents[id]
		p.section("Agent " + terminalText(id))

		if agent.Capabilities.Requested == nil {
			p.field("Capabilities", "inherited")
		} else {
			p.field("Capabilities", fmt.Sprint(agent.Capabilities.Requested))
		}

		defaults := "explicit tool selection"

		if agent.Capabilities.Inherited {
			defaults = "inherited from client"
		}

		p.field("Tool defaults", defaults)

		for _, tool := range agent.Capabilities.Granted {
			p.field("Native tool", fmt.Sprintf("%s = %v", tool.Name, tool.Capabilities))
		}

		if agent.NativeTools != nil {
			p.field("Added tools", fmt.Sprint(agent.NativeTools))
		}

		if !agent.Capabilities.Inherited {
			p.field("Final tools", fmt.Sprint(agent.Tools))
		}

		p.field("Model", settingText(agent.Model))
		p.field("Effort", settingText(agent.Effort))

		for _, disclosure := range agent.Capabilities.Disclosures {
			p.note(disclosure)
		}
	}

	p.skillReview(result.Compilation.Skills)
	p.section("Changes")
	created, updated := 0, 0

	for _, change := range result.Changes {
		style, marker := p.success, "+ CREATE"

		if change.Action == "update" {
			style, marker = p.warning, "~ UPDATE"
			updated++
		} else {
			created++
		}

		fmt.Fprintln(p.output)
		fmt.Fprintln(p.output, p.styled(style, marker)+"  "+terminalText(change.File.Path))

		if change.After.Executable != nil {
			before := "absent"
			if change.Before.Executable != nil {
				before = strconv.FormatBool(*change.Before.Executable)
			}

			p.field("Owner execute", before+" -> "+strconv.FormatBool(*change.After.Executable))
		}

		if change.File.Resource.Kind == spec.SkillKind && (!utf8.Valid(change.Before.Content) || !utf8.Valid(change.After.Content) || bytes.IndexByte(change.Before.Content, 0) >= 0 || bytes.IndexByte(change.After.Content, 0) >= 0) {
			p.binarySkillChange(change.Before, change.After)
		} else {
			p.diff(change.File.Path, change.Before.Content, change.After.Content)
		}
	}

	for _, name := range result.Retained {
		fmt.Fprintln(p.output, "= RETAIN  "+terminalText(name)+" (resource removed; ownership preserved)")
	}

	for _, retained := range result.RetainedResources {
		if retained.Resource.Kind == spec.SkillKind {
			p.note("Retained skill files may remain discoverable or affect execution; removing declarations does not remove their outputs.")
			break
		}
	}

	if len(result.Changes) == 0 {
		fmt.Fprintln(p.output, "No configuration changes.")
	}

	fmt.Fprintln(p.output)
	fmt.Fprintf(p.output, "%d to create · %d to update · %d retained\n", created, updated, len(result.Retained))

	if result.OwnershipChanged {
		fmt.Fprintln(p.output, "Client ownership will be updated.")
	}
}

func (p *presenter) mcpHandoff(id client.ID) {
	name := string(id)
	switch id {
	case client.Copilot:
		name = "Copilot"
	case client.ClaudeCode:
		name = "Claude Code"
	case client.Codex:
		name = "Codex"
	case client.Antigravity:
		name = "Antigravity"
	case client.Cursor:
		name = "Cursor"
	}

	next := "Use /mcp in " + name + " to check connections."
	switch id {
	case client.Copilot, client.Codex, client.Antigravity:
		next = "Check MCP connections in " + name + "."
	case client.Cursor:
		next = "Open Tools & MCP in Cursor settings to check connections."
	}

	p.field("MCP handoff", "OpenLune has not started MCP servers.")
	p.field("", "The client starts local servers and connects to HTTP servers.")
	p.field("Next", next)
	p.field("", "Complete project trust and sign-in there when prompted.")
}

func (p *presenter) next(directory, manifestPath string) {
	next := "openlune apply"
	if directory != "" && directory != "." {
		next += " --directory '" + strings.ReplaceAll(directory, "'", "'\"'\"'") + "'"
	}

	if manifestPath != "" && manifestPath != manifest.DefaultPath {
		next += " --manifest '" + strings.ReplaceAll(manifestPath, "'", "'\"'\"'") + "'"
	}

	instruction := "Next: " + next + " (reviews a fresh plan)"
	if terminalText(next) != next {
		instruction = "Next: run openlune apply with the same --manifest argument (reviews a fresh plan; manifest path contains nonprinting characters)."
		if directory != "" && directory != "." {
			instruction = "Next: run openlune apply with the same --directory and --manifest arguments (reviews a fresh plan; a path contains nonprinting characters)."
		}
	}

	fmt.Fprintln(p.output, p.styled(p.muted, instruction))
}

func settingText(setting adapter.Setting) string {
	if setting.Inherited {
		return "inherited"
	}

	return strconv.Quote(setting.Value)
}

// diff shows all changed lines in one hunk. It omits the common prefix and
// suffix, escapes source controls, and leaves source bytes unchanged.
func (p *presenter) diff(name string, beforeContent, afterContent []byte) {
	before := strings.SplitAfter(string(beforeContent), "\n")
	after := strings.SplitAfter(string(afterContent), "\n")
	prefix := 0

	for prefix < len(before) && prefix < len(after) && before[prefix] == after[prefix] {
		prefix++
	}

	beforeEnd, afterEnd := len(before), len(after)

	for beforeEnd > prefix && afterEnd > prefix && before[beforeEnd-1] == after[afterEnd-1] {
		beforeEnd--
		afterEnd--
	}

	fmt.Fprintln(p.output, p.styled(p.muted, "--- "+terminalText(name)+" (before)"))
	fmt.Fprintln(p.output, p.styled(p.muted, "+++ "+terminalText(name)+" (after)"))

	for _, group := range []struct {
		marker string
		lines  []string
		style  lipgloss.Style
	}{
		{
			marker: "-",
			lines:  before[prefix:beforeEnd],
			style:  p.failure,
		},
		{
			marker: "+",
			lines:  after[prefix:afterEnd],
			style:  p.success,
		},
	} {
		for _, line := range group.lines {
			if line == "" {
				continue
			}

			fmt.Fprintln(p.output, p.styled(group.style, group.marker+terminalText(strings.TrimSuffix(line, "\n"))))

			if !strings.HasSuffix(line, "\n") {
				fmt.Fprintln(p.output, "\\ No newline at end of file")
			}
		}
	}
}
