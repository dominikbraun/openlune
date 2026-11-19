package cli

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"

	"github.com/charmbracelet/x/ansi"
	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
)

func (p *presenter) plan(command, directory, manifestPath string, result planning.Result) {
	if p.details {
		p.technicalPlan(command, directory, manifestPath, result)
		return
	}

	p.heading(command)

	if directory != "" && directory != "." {
		p.field("Directory", directory)
	}

	p.field("Client", string(result.Client))
	p.environment(result)
	p.preparation(result)
	p.environmentNotices(result)

	if command == "plan" {
		fmt.Fprintln(p.output)
		p.next(directory, manifestPath)
	}
}

// treeLine escapes declaration text before rendering it without emphasis.
func (p *presenter) treeLine(prefix, text string) {
	p.styledTreeLine(prefix, terminalText(text))
}

// styledTreeLine wraps trusted spans whose declaration text is already escaped.
// ANSI-aware wrapping measures visible cells and preserves styling across lines.
func (p *presenter) styledTreeLine(prefix, text string) {
	width := max(1, p.terminal.Width-ansi.StringWidth(prefix))
	wrapped := ansi.Wrap(text, width, "")
	wrapped = ansi.Hardwrap(wrapped, width, true)
	branch := p.styled(p.muted, prefix)
	fmt.Fprintln(p.output, branch+strings.ReplaceAll(wrapped, "\n", "\n"+strings.Repeat(" ", ansi.StringWidth(prefix))))
}

func (p *presenter) resourceTitle(kind, name, action string) string {
	title := p.styled(p.accent, terminalText(name))

	if kind != "" {
		title = p.styled(p.muted, terminalText(kind)+" ") + title
	}

	label, style := "unchanged", p.muted

	switch action {
	case "create":
		label, style = "add", p.success
	case "update":
		label, style = "update", p.warning
	}

	return title + p.styled(p.muted, " · ") + p.styled(style, label)
}

func (p *presenter) treeField(label, value string) string {
	return p.styled(p.muted, terminalText(label)+": ") + terminalText(value)
}

func (p *presenter) preparationStyle(status mcp.ServerStatus) lipgloss.Style {
	switch status {
	case mcp.Reuse, mcp.External:
		return p.success
	case mcp.Install:
		return p.warning
	default:
		return p.muted
	}
}

func (p *presenter) initializationStyle(initializer *initialization.Plan) lipgloss.Style {
	if initializer.Inputs != nil && initializer.Requirement == initialization.Unchanged && initializer.Decision == initialization.NoDecision {
		return p.success
	}

	return p.warning
}

func (p *presenter) environment(result planning.Result) {
	type node struct {
		title    string
		children []string
	}

	var nodes []node

	for _, file := range result.Compilation.Files {
		if file.Resource.Kind == spec.InstructionsKind {
			nodes = append(nodes, node{title: p.resourceTitle("", "Project instructions", result.ResourceActions[file.Resource])})
			break
		}
	}

	for _, id := range slices.Sorted(maps.Keys(result.Compilation.Agents)) {
		agent := result.Compilation.Agents[id]
		name := displayName(agent.NativeName, id)
		children := []string{}

		if agent.Description != "" {
			children = append(children, terminalText(agent.Description))
		}

		var settings []string

		if !agent.Model.Inherited {
			settings = append(settings, p.treeField("Model", agent.Model.Value))
		}

		if !agent.Effort.Inherited {
			settings = append(settings, p.treeField("Effort", agent.Effort.Value))
		}

		if len(settings) != 0 {
			children = append(children, strings.Join(settings, p.styled(p.muted, " · ")))
		}

		tools := "client defaults"

		if !agent.Capabilities.Inherited {
			requested := make([]string, len(agent.Capabilities.Requested))

			for index, capability := range agent.Capabilities.Requested {
				label := string(capability)
				switch capability {
				case "files.read":
					label = "read files"
				case "files.find":
					label = "find files"
				case "files.write":
					label = "create and modify files"
				case "files.search":
					label = "search content"
				}
				requested[index] = label
			}

			tools = strings.Join(requested, ", ")
			if len(requested) == 0 {
				tools = "none requested"
				if len(agent.NativeTools) != 0 {
					tools = "no portable capabilities"
				}
			}
		}

		children = append(children, p.treeField("Tool access", tools))

		if len(agent.NativeTools) != 0 {
			children = append(children, p.treeField("Native additions", strings.Join(agent.NativeTools, ", ")))
		}
		resource := spec.Resource{
			Kind: spec.AgentKind,
			ID:   id,
		}

		for _, deviation := range resourceDeviations(result, resource) {
			children = append(children, p.styled(p.warning, terminalText(deviation)))
		}

		nodes = append(nodes, node{
			title:    p.resourceTitle("Agent", name, result.ResourceActions[resource]),
			children: children,
		})
	}

	for _, id := range slices.Sorted(maps.Keys(result.Compilation.Skills)) {
		skill := result.Compilation.Skills[id]
		resource := spec.Resource{
			Kind: spec.SkillKind,
			ID:   id,
		}

		nodes = append(nodes, node{
			title: p.resourceTitle("Skill", displayName(skill.Metadata.Name, id), result.ResourceActions[resource]),
			children: []string{
				terminalText(skill.Metadata.Description),
				p.treeField("Invoke", skillInvocationText(skill.InvocationNames)),
				p.treeField("Behavior", "client defaults for invocation, tools and model"),
			},
		})
	}

	for _, server := range result.MCP.Servers {
		exposure := result.Compilation.MCP[server.ID]
		resource := spec.Resource{
			Kind: spec.MCPKind,
			ID:   server.ID,
		}
		action := result.ResourceActions[resource]

		if action == "" {
			action = server.ConfigurationAction
		}

		tools := "all advertised tools (inherited)"

		if !exposure.Inherited {
			tools = strings.Join(exposure.Tools, ", ")
			if len(exposure.Tools) == 0 {
				tools = "none requested"
			}
		}

		status := "external prerequisite checked; user managed"
		switch server.Status {
		case mcp.Install:
			status = "install declared dependencies"
		case mcp.Reuse:
			status = "existing installation checked; reuse"
		case mcp.HTTP:
			status = "HTTP connection and authentication handled by client"
		}

		children := []string{
			p.treeField("Server exposure", tools),
		}

		for _, deviation := range resourceDeviations(result, resource) {
			children = append(children, p.styled(p.warning, terminalText(deviation)))
		}

		children = append(children, p.styled(p.muted, "Preparation: ")+p.styled(p.preparationStyle(server.Status), terminalText(status)))

		if server.URL != "" {
			children = append(children, p.treeField("URL", server.URL))
		}

		if server.LaunchPending {
			children = append(children, p.treeField("Launch", "prepare command discovery in existing installation"))
		}

		if initializer := server.Initialization; initializer != nil {
			status := initializerStatus(server.ID, initializer)
			if initializer.Inputs == nil {
				status += "; command discovery pending after installation"
			}

			children = append(children, p.styled(p.muted, "Initialization: ")+p.styled(p.initializationStyle(initializer), terminalText(status)))
		}

		nodes = append(nodes, node{
			title:    p.resourceTitle("MCP server", displayName(exposure.NativeName, server.ID), action),
			children: children,
		})
	}

	p.section("Development environment")

	for index, item := range nodes {
		p.treeLine("│", "")

		branch, stem := "├─ ", "│    "

		if index == len(nodes)-1 {
			branch, stem = "└─ ", "     "
		}

		p.styledTreeLine(branch, item.title)

		for _, child := range item.children {
			p.styledTreeLine(stem, child)
		}
	}

	if len(nodes) == 0 {
		p.treeLine("", "No resources declared.")
	}

	if len(result.Changes) == 0 {
		fmt.Fprintln(p.output, "\n"+p.styled(p.muted, "No configuration changes."))
	}
}

func initializerStatus(id string, initializer *initialization.Plan) string {
	switch initializer.Requirement {
	case initialization.Fresh:
		return "will run"
	case initialization.Unchanged:
		if initializer.Decision == initialization.Rerun {
			return "will rerun (explicitly requested)"
		}
		return "reuse previous success"
	case initialization.RetryRequired:
		if initializer.Decision == initialization.Retry {
			return "will retry (explicitly requested)"
		}
		return "retry required: --retry-init " + id
	case initialization.RerunRequired:
		if initializer.Decision == initialization.Rerun {
			return "will rerun (explicitly requested)"
		}
		return "rerun required: --rerun-init " + id
	default:
		if initializer.Requirement == "" {
			return "preparation pending"
		}

		return string(initializer.Requirement)
	}
}

func displayName(name, id string) string {
	if name == "" || name == id {
		return id
	}

	return name + " (" + id + ")"
}

// deviatingResources names each affected declaration once, in plan order.
func deviatingResources(deviations []adapter.Deviation) []string {
	names := make([]string, len(deviations))

	for index, deviation := range deviations {
		names[index] = string(deviation.Resource.Kind) + " " + deviation.Resource.ID
	}

	return slices.Compact(names)
}

// resourceDeviations marks deviations the client's last apply already published.
func resourceDeviations(result planning.Result, resource spec.Resource) []string {
	var texts []string

	for _, deviation := range result.Compilation.Deviations {
		if deviation.Resource != resource {
			continue
		}

		label := "Accepted deviation: "
		if slices.Contains(result.UnacceptedDeviations, deviation) {
			label = "Deviation: "
		}

		texts = append(texts, label+deviation.Message)
	}

	return texts
}

func commandText(command string, arguments []string) string {
	parts := append([]string{command}, arguments...)

	for index, part := range parts {
		if part == "" || strings.ContainsFunc(part, func(character rune) bool {
			return !unicode.IsLetter(character) && !unicode.IsNumber(character) && !strings.ContainsRune("-._/:=@%+,", character)
		}) {
			parts[index] = strconv.Quote(part)
		}
	}

	return strings.Join(parts, " ")
}

func (p *presenter) declaredEnvironment(label string, values map[string]string) {
	for _, name := range slices.Sorted(maps.Keys(values)) {
		p.field(label, name+"="+strconv.Quote(values[name]))
	}
}

func (p *presenter) preparation(result planning.Result) {
	installation, initializes := false, false

	for _, server := range result.MCP.Servers {
		initializer := server.Initialization
		install := server.Status == mcp.Install
		launchChanged := server.LaunchChanged || server.LaunchPending

		if !install && !launchChanged && (initializer == nil || initializer.Requirement == initialization.Unchanged && initializer.Decision == "") {
			continue
		}

		p.section("Prepare MCP " + terminalText(server.ID))

		if install {
			installation = true

			for _, tool := range server.Recipe.Tools {
				p.field("Install", tool.Tool+" @ "+tool.VersionRequest)
			}
		}

		if server.LaunchPending {
			p.field("Preparation", "discover launch command in existing installation; tools are reused")
		}

		if (install || launchChanged) && server.Launch != nil {
			p.field("Command", commandText(server.Launch.Command, server.Launch.Arguments))
			p.declaredEnvironment("Launch env", server.Launch.Environment)
			p.declaredEnvironmentSources(server.EnvironmentFrom)
		}

		if initializer == nil || initializer.Requirement == initialization.Unchanged && initializer.Decision == "" {
			continue
		}

		initializes = true

		p.field("Init command", commandText(initializer.Declaration.Command, initializer.Declaration.Arguments))
		p.declaredEnvironment("Init env", initializer.Declaration.Environment)

		if server.External != nil {
			p.declaredEnvironment("Server env", server.External.Environment)
		} else if server.Recipe != nil {
			p.declaredEnvironment("Server env", server.Recipe.Launch.Environment)
		}

		if initializer.Decision != "" {
			p.field("Init decision", string(initializer.Decision))
		}

		if initializer.Inputs != nil {
			p.field("Executable", initializer.Inputs.Executable)
			p.field("Working dir", initializer.Inputs.RepositoryRoot)
			if initializer.Inputs.InstallationID == "" {
				p.field("Environment", "apply process environment with declared overrides")
			}
		} else {
			p.field("Working dir", "repository root; command discovery follows installation")
		}
	}

	if initializes {
		p.note("Initialization can change repository or external files; those effects remain if apply fails.")
	}

	if installation {
		p.note("Dependency setup may download and run third-party code.")
	}
}

func (p *presenter) environmentNotices(result planning.Result) {
	for _, notice := range result.Notices {
		p.note(notice)
	}

	for _, retained := range result.RetainedResources {
		label := string(retained.Resource.Kind) + " " + retained.Resource.ID
		location := retained.Path

		if retained.NativeName != "" {
			location += " (" + retained.NativeName + ")"
		}

		if retained.Resource.Kind == spec.MCPLaunchKind {
			p.note("Retained MCP launch settings at " + location + "; removed declarations do not remove saved settings.")
		} else if retained.Resource.Kind == spec.SkillKind {
			p.note("Retained skill " + retained.Resource.ID + " at " + location + "; removed skill files can remain discoverable or affect execution.")
		} else {
			p.note("Retained " + strings.TrimSpace(label) + " at " + location + "; removed declarations can remain discoverable.")
		}
	}
}

func (p *presenter) declaredEnvironmentSources(sources map[string]spec.EnvironmentSources) {
	for _, target := range slices.Sorted(maps.Keys(sources)) {
		p.field("Launch envFrom", target+" ← "+strings.Join(sources[target], " → "))
	}
}
