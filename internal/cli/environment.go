package cli

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/credentialstore"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/verification"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// attribute is one labeled fact about a resource. Its value is escaped and may
// carry styling.
type attribute struct {
	label string
	value string
}

// entry is one declared resource in review order.
type entry struct {
	resource spec.Resource
	kind     string
	name     string
	// action is "create", "update", "remove", or empty when configuration is
	// unchanged.
	action string
	// prepares reports installation, launch or initialization work beyond
	// publishing configuration.
	prepares    bool
	description string
	attributes  []attribute
	notes       []string
}

func (e *entry) add(label, value string) {
	e.attributes = append(e.attributes, attribute{
		label: label,
		value: value,
	})
}

func (e entry) changes() bool {
	return e.action != "" || e.prepares
}

// plan reviews what apply would change. Unchanged resources stay on one line;
// --details expands every resource and adds file diffs.
func (p *presenter) plan(command, directory, manifestPath string, result planning.Result) {
	p.header(command, result, directory, manifestPath)
	var entries []entry

	// A run that covers several clients reviews each client's resources.
	for _, setup := range covered(result) {
		if result.Clients != nil {
			p.section(clientName(setup.Client))
		}

		clientEntries := p.entries(setup)
		p.resources(clientEntries, setup, nil)
		p.notices(setup)
		entries = append(entries, clientEntries...)
	}

	if p.details {
		p.changes(result)
	}

	pending := pendingWork(result) || slices.ContainsFunc(entries, entry.changes)
	counts := changeCounts(entries)
	recorded := clientNames(result) + " is set up here."

	if result.Clients != nil {
		recorded = clientNames(result) + " are set up here."
	}

	// Apply's resource markers already say what changes, and its checklist
	// follows the list.
	if command == "apply" && counts != "" {
		return
	}

	p.blank()

	switch {
	case len(entries) == 0 && pending:
		p.hint("The manifest declares no resources; apply only records that " + recorded)
	case len(entries) == 0:
		p.hint("The manifest declares no resources.")
	case !pending:
		p.done("Up to date.")

		return
	case counts != "":
		p.hint(counts)
	case len(result.UnacceptedDeviations) != 0:
		p.hint("No resource changes; apply asks you to accept the deviations above.")
	default:
		p.hint("No resource changes; apply only records that " + recorded)
	}

	if command == "plan" && pending {
		p.next(directory, manifestPath)
	}
}

// verification marks each resource as matching or failing and reports whether
// the applied setup matches. Findings outside listed resources follow the list.
func (p *presenter) verification(result verification.Result) bool {
	var unlisted []string

	for _, setup := range covered(result.Environment) {
		entries := p.entries(setup)
		findings := make(map[spec.Resource][]string)

		for _, finding := range result.Findings {
			if finding.Client != "" && finding.Client != setup.Client {
				continue
			}

			message := finding.Message

			if p.details && finding.Path != "" {
				message = finding.Path + ": " + finding.Message
			}

			if slices.ContainsFunc(entries, func(item entry) bool { return item.resource == finding.Resource }) {
				if !slices.Contains(findings[finding.Resource], message) {
					findings[finding.Resource] = append(findings[finding.Resource], message)
				}

				continue
			}

			if !p.details {
				label := strings.TrimSpace(string(finding.Resource.Kind) + " " + finding.Resource.ID)

				if finding.Resource.Kind == spec.MCPLaunchKind {
					label = "MCP launch settings"
				} else if label == "" {
					label = "Local records"
				}

				message = label + ": " + message
			}

			if result.Environment.Clients != nil && finding.Client != "" {
				message = clientName(finding.Client) + " " + message
			}

			if !slices.Contains(unlisted, message) {
				unlisted = append(unlisted, message)
			}
		}

		if result.Environment.Clients != nil {
			p.section(clientName(setup.Client))
		}

		p.resources(entries, setup, findings)
		p.notices(setup)
	}

	if len(unlisted) != 0 {
		p.blank()
	}

	for _, message := range unlisted {
		p.problem(message)
	}

	p.blank()

	for _, notice := range result.Notices {
		p.note("MCP server " + notice.Resource.ID + ": " + notice.Message)
	}

	if len(result.Notices) != 0 {
		p.blank()
	}

	if len(result.Findings) == 0 {
		p.done("Setup matches the manifest.")

		return true
	}

	remedies := make(map[verification.Remedy]bool)

	for _, finding := range result.Findings {
		remedies[finding.Remedy] = true
	}

	// Apply neither stores a credential nor installs a command a client
	// starts, so those are named only when apply has nothing left to do.
	if remedies[verification.Apply] {
		p.line(margin, p.styled(p.failure, "Setup differs from the manifest."))
		p.hint("Run openlune apply to bring it up to date.")

		return false
	}

	if remedies[verification.StoreCredential] {
		p.line(margin, p.styled(p.failure, "Setup matches the manifest, but stored credentials are missing."))
		p.hint("Store them with openlune secret set, then verify again.")
	}

	if remedies[verification.InstallCommand] {
		p.line(margin, p.styled(p.failure, "Setup matches the manifest, but commands MCP servers start are missing."))
		p.hint("Install them where the clients that start the servers find them, then verify again.")
	}

	return false
}

// credentialNotice lists launch credentials apply could not confirm. Apply
// succeeds without them; the client's launch does not. A target the client's
// environment may set is named only when apply changed its server, so a
// contributor who supplies it that way is not told again on every run.
func (p *presenter) credentialNotice(result planning.Result, secrets credentialstore.Store) {
	changed := make(map[string]bool)

	for _, server := range result.MCP.Servers {
		changed[server.ID] = server.ConfigurationAction != "" || server.LaunchChanged
	}

	blank := true

	for _, gap := range mcp.CredentialGaps(result.MCP.Servers, secrets) {
		if gap.ClientEnvironment() && !changed[gap.ServerID] {
			continue
		}

		if blank {
			p.blank()
			blank = false
		}

		p.note("MCP server " + gap.ServerID + ": " + gap.Message())
	}
}

// pendingWork reports whether apply would write, install, prepare or
// initialize anything, or needs a deviation accepted. Recording listed
// clients' outputs is not reviewed work.
func pendingWork(result planning.Result) bool {
	if len(result.Changes) != 0 || result.OwnershipChanged && !result.RecordOnly || len(result.UnacceptedDeviations) != 0 {
		return true
	}

	return slices.ContainsFunc(result.MCP.Servers, prepares)
}

func prepares(server mcp.ServerPlan) bool {
	return server.Recipe != nil && server.Status != mcp.Reuse || server.LaunchChanged || server.LaunchPending || initializes(server.Initialization)
}

func initializes(initializer *initialization.Plan) bool {
	return initializer != nil && (initializer.Requirement != initialization.Unchanged || initializer.Decision != initialization.NoDecision)
}

// changeCounts counts the resources whose configuration or preparation
// changes, or returns an empty string when none does.
func changeCounts(entries []entry) string {
	added, updated, removed := 0, 0, 0

	for _, item := range entries {
		switch {
		case item.action == "create":
			added++
		case item.action == "remove":
			removed++
		case item.changes():
			updated++
		}
	}

	if added+updated+removed != 0 {
		var parts []string

		for _, part := range []struct {
			number int
			label  string
		}{
			{
				number: added,
				label:  "to add",
			},
			{
				number: updated,
				label:  "to update",
			},
			{
				number: removed,
				label:  "to remove",
			},
			{
				number: len(entries) - added - updated - removed,
				label:  "unchanged",
			},
		} {
			if part.number != 0 {
				parts = append(parts, strconv.Itoa(part.number)+" "+part.label)
			}
		}

		return strings.Join(parts, " · ")
	}

	return ""
}

func (p *presenter) entries(result planning.Result) []entry {
	var entries []entry

	for _, id := range slices.Sorted(maps.Keys(result.Compilation.Instructions)) {
		entries = append(entries, p.instructions(result, id))
	}

	for _, id := range slices.Sorted(maps.Keys(result.Compilation.Agents)) {
		entries = append(entries, p.agent(result, id))
	}

	for _, id := range slices.Sorted(maps.Keys(result.Compilation.Skills)) {
		entries = append(entries, p.skill(result, id))
	}

	for _, server := range result.MCP.Servers {
		entries = append(entries, p.server(result, server))
	}

	return replacements(removals(entries, result), result)
}

// replacements warns on each resource whose listed output apply replaces
// although this checkout has no record of writing it, so a hand-written file
// is not replaced unnoticed.
func replacements(entries []entry, result planning.Result) []entry {
	for _, replaced := range result.Replaced {
		index := slices.IndexFunc(entries, func(item entry) bool { return item.resource == replaced.Resource })
		if index < 0 {
			continue
		}

		location := replaced.Path
		if replaced.NativeName != "" {
			location = replaced.NativeName + " in " + replaced.Path
		}

		entries[index].notes = append(entries[index].notes, "Replaces "+location+", which this checkout has no record of writing.")
	}

	return entries
}

// removals names each file and native entry apply deletes on its
// resource. Resources that are no longer declared follow the declared ones.
func removals(entries []entry, result planning.Result) []entry {
	for _, removed := range result.Removed {
		if len(removed.KeptFor) != 0 {
			continue
		}

		index := slices.IndexFunc(entries, func(item entry) bool { return item.resource == removed.Resource })
		if index < 0 {
			kind := "MCP launch settings"

			switch removed.Resource.Kind {
			case spec.InstructionsKind:
				kind = "Instructions"
			case spec.AgentKind:
				kind = "Agent"
			case spec.SkillKind:
				kind = "Skill"
			case spec.MCPKind:
				kind = "MCP server"
			}

			index = len(entries)
			entries = append(entries, entry{
				resource: removed.Resource,
				kind:     kind,
				name:     removed.Resource.ID,
				action:   "remove",
			})
		}

		if removed.NativeName != "" {
			entries[index].add("remove", terminalText(removed.NativeName+" in "+removed.Path))
		} else {
			entries[index].add("remove", terminalText(removed.Path))
		}
	}

	return entries
}

func (p *presenter) instructions(result planning.Result, id string) entry {
	resource := spec.Resource{
		Kind: spec.InstructionsKind,
		ID:   id,
	}
	item := entry{
		resource: resource,
		kind:     "Instructions",
		name:     id,
		action:   result.ResourceActions[resource],
	}

	if paths := result.Compilation.Instructions[id].Paths; paths != nil {
		item.add("paths", terminalText(jsonText(paths)))
	} else if p.details {
		item.add("paths", p.styled(p.muted, "whole repository"))
	}

	if p.details {
		for _, file := range result.Compilation.Files {
			if file.Resource == resource {
				item.add("file", terminalText(file.Path))
			}
		}
	}

	return item
}

func (p *presenter) agent(result planning.Result, id string) entry {
	agent := result.Compilation.Agents[id]
	resource := spec.Resource{
		Kind: spec.AgentKind,
		ID:   id,
	}
	item := entry{
		resource:    resource,
		kind:        "Agent",
		name:        displayName(agent.NativeName, id),
		action:      result.ResourceActions[resource],
		description: agent.Description,
		notes:       agent.Capabilities.Disclosures,
	}

	for _, setting := range []struct {
		label string
		value adapter.Setting
	}{
		{
			label: "model",
			value: agent.Model,
		},
		{
			label: "effort",
			value: agent.Effort,
		},
	} {
		if !setting.value.Inherited {
			item.add(setting.label, terminalText(setting.value.Value))
		} else if p.details {
			item.add(setting.label, p.styled(p.muted, "client default"))
		}
	}

	if !agent.Capabilities.Inherited {
		item.add("tools", p.capabilities(agent.Capabilities.Requested))
	} else if p.details {
		item.add("tools", p.styled(p.muted, "client defaults"))
	}

	if len(agent.NativeTools) != 0 {
		item.add("native tools", terminalText(strings.Join(agent.NativeTools, ", ")))
	}

	if len(agent.Skills) != 0 {
		item.add("skills", terminalText(strings.Join(agent.Skills, ", ")))
	} else if agent.Skills != nil {
		item.add("skills", "none")
	} else if p.details {
		item.add("skills", p.styled(p.muted, "client defaults"))
	}

	if len(agent.MCP) != 0 {
		item.add("mcp", terminalText(strings.Join(agent.MCP, ", ")))
	} else if agent.MCP != nil {
		item.add("mcp", "none")
	} else if p.details {
		item.add("mcp", p.styled(p.muted, "client defaults"))
	}

	if p.details {
		for _, tool := range agent.Capabilities.Granted {
			capabilities := make([]string, len(tool.Capabilities))

			for index, capability := range tool.Capabilities {
				capabilities[index] = string(capability)
			}

			item.add("grants", terminalText(tool.Name+" for "+strings.Join(capabilities, ", ")))
		}

		if !agent.Capabilities.Inherited {
			item.add("allowlist", terminalText(jsonText(agent.Tools)))
		}
	}

	return item
}

// capabilities names requested capabilities in plain words. --details keeps
// the declared identifiers.
func (p *presenter) capabilities(requested []spec.Capability) string {
	if len(requested) == 0 {
		return "none"
	}

	labels := make([]string, len(requested))

	for index, capability := range requested {
		label := string(capability)

		if !p.details {
			switch capability {
			case "files.read":
				label = "read files"
			case "files.find":
				label = "find files"
			case "files.search":
				label = "search content"
			case "files.write":
				label = "write files"
			case "web.fetch":
				label = "fetch URLs"
			case "web.search":
				label = "search the web"
			case "shell.exec":
				label = "run shell commands"
			case "agents.delegate":
				label = "delegate to agents"
			}
		}

		labels[index] = label
	}

	return terminalText(strings.Join(labels, ", "))
}

func (p *presenter) skill(result planning.Result, id string) entry {
	skill := result.Compilation.Skills[id]
	resource := spec.Resource{
		Kind: spec.SkillKind,
		ID:   id,
	}
	item := entry{
		resource:    resource,
		kind:        "Skill",
		name:        displayName(skill.Metadata.Name, id),
		action:      result.ResourceActions[resource],
		description: skill.Metadata.Description,
		notes:       skill.Disclosures,
	}

	item.add("invoke", terminalText(skillInvocationText(skill.InvocationNames)))

	// allowed-tools pre-approves tools rather than restricting the skill to them.
	if skill.Metadata.AllowedTools != nil {
		tools := "none"

		if strings.TrimSpace(*skill.Metadata.AllowedTools) != "" {
			tools = terminalText(*skill.Metadata.AllowedTools)
		}

		item.add("pre-approves", tools)
	}

	if p.details {
		skillDetails(&item, skill)
	}

	return item
}

func (p *presenter) server(result planning.Result, server mcp.ServerPlan) entry {
	exposure := result.Compilation.MCP[server.ID]
	resource := spec.Resource{
		Kind: spec.MCPKind,
		ID:   server.ID,
	}
	item := entry{
		resource: resource,
		kind:     "MCP server",
		name:     displayName(exposure.NativeName, server.ID),
		action:   result.ResourceActions[resource],
		prepares: prepares(server),
		notes:    exposure.Disclosures,
	}

	if item.action == "" {
		item.action = server.ConfigurationAction
	}

	if server.URL != "" {
		item.add("url", terminalText(server.URL))
	}

	declaredEnvironment(&item, "header", server.Headers)

	// References are shown as declared; the client resolves them, not OpenLune.
	for _, name := range slices.Sorted(maps.Keys(server.HeadersFrom)) {
		declared := server.HeadersFrom[name].Render(func(variable string) string { return "${env:" + variable + "}" })
		item.add("header from", terminalText(name)+"="+strconv.Quote(declared))
	}

	if !exposure.Inherited {
		tools := strings.Join(exposure.Tools, ", ")

		switch {
		case len(exposure.Tools) == 0:
			tools = "none"
		case slices.Contains(exposure.Tools, "*"):
			tools = "all advertised"
		}

		item.add("tools", terminalText(tools))
	} else if p.details {
		item.add("tools", p.styled(p.muted, "all advertised, including future tools"))
	}

	if p.details {
		item.add("status", p.styled(p.preparationStyle(server.Status), terminalText(string(server.Status))))
	}

	if server.Recipe != nil {
		label := "install"
		if server.Status == mcp.Reuse {
			label = "installed"
		}

		if server.Status != mcp.Reuse || p.details {
			for _, tool := range server.Recipe.Tools {
				item.add(label, terminalText(tool.Tool+"@"+tool.VersionRequest))
			}

			declaredEnvironment(&item, label+" env", server.Recipe.Environment)
			environmentSources(&item, label+" env from", server.Recipe.EnvironmentFrom)
		}
	}

	if server.LaunchPending {
		item.add("launch", "find the command in the existing installation; nothing is reinstalled")
	}

	if server.Launch != nil {
		item.add("command", commandText(server.Launch.Command, server.Launch.Arguments))
		declaredEnvironment(&item, "env", server.Launch.Environment)

		environmentSources(&item, "env from", server.EnvironmentFrom)
	}

	if p.details && server.Installation != nil {
		item.add("host", terminalText(server.Installation.Platform))
		item.add("mise", terminalText(server.Installation.MiseVersion))
	}

	if initializer := server.Initialization; initializer != nil && (p.details || initializes(initializer)) {
		status := initializerStatus(server.ID, initializer)
		command := commandText(initializer.Declaration.Command, initializer.Declaration.Arguments)
		item.add("init", command+p.styled(p.muted, " · ")+p.styled(p.initializationStyle(initializer), terminalText(status)))
		declaredEnvironment(&item, "init env", initializer.Declaration.Environment)

		if p.details && initializer.Inputs != nil {
			digest, _ := initializer.Inputs.Digest()
			item.add("init path", terminalText(initializer.Inputs.Executable))
			item.add("init dir", terminalText(initializer.Inputs.RepositoryRoot))
			item.add("init inputs", terminalText(digest))

			if initializer.Inputs.InstallationID != "" {
				item.add("init install", terminalText(initializer.Inputs.InstallationID))
				item.add("init context", terminalText(jsonText(initializer.Inputs.Environment)))
			} else {
				item.add("init context", "apply's environment, then server env, then init env")
			}
		}
	}

	return item
}

func declaredEnvironment(item *entry, label string, values map[string]string) {
	for _, name := range slices.Sorted(maps.Keys(values)) {
		item.add(label, terminalText(name)+"="+strconv.Quote(values[name]))
	}
}

// environmentSources shows reference names only; values are resolved at execution.
func environmentSources(item *entry, label string, sources map[string]spec.EnvironmentSources) {
	for _, target := range slices.Sorted(maps.Keys(sources)) {
		item.add(label, terminalText(target+" ← "+strings.Join(sources[target], " → ")))
	}
}

// resources draws entries as a tree in review order. Findings are verification
// problems by resource; a non-nil map marks each resource as verified or
// failing instead of naming the change apply would make.
func (p *presenter) resources(entries []entry, result planning.Result, findings map[spec.Resource][]string) {
	for index, item := range entries {
		branch, stem := "├─ ", "│    "
		if index == len(entries)-1 {
			branch, stem = "└─ ", "     "
		}

		branch, stem = margin+p.styled(p.muted, branch), margin+p.styled(p.muted, stem)

		// child prints one line the resource owns, keeping the stem on wraps.
		child := func(lead, text string) {
			p.hang(stem+lead, stem+strings.Repeat(" ", ansi.StringWidth(lead)), text)
		}

		if index == 0 {
			p.blank()
		} else if p.details {
			// Expanded resources are long enough to need separation.
			p.line(margin, p.styled(p.muted, "│"))
		}

		symbol, style := "·", p.muted
		expanded := p.details

		switch {
		case findings != nil && (item.changes() || len(findings[item.resource]) != 0):
			symbol, style = "✗", p.failure
		case findings != nil:
			symbol, style = "✓", p.success
		case item.action == "create":
			symbol, style, expanded = "+", p.success, true
		case item.action == "remove":
			symbol, style, expanded = "-", p.failure, true
		case item.changes():
			symbol, style, expanded = "~", p.warning, true
		}

		title := p.styled(p.strong, item.kind)
		if item.name != "" {
			title = p.styled(p.muted, item.kind+" ") + p.styled(p.strong, terminalText(item.name))
		}

		p.hang(branch+p.styled(style, symbol)+" ", stem, title)

		if expanded {
			p.expand(item, child)
		}

		for _, deviation := range result.Compilation.Deviations {
			// Verification checks what was applied; acceptance belongs to review.
			if deviation.Resource != item.resource || findings != nil && !p.details {
				continue
			}

			// A listed client's deviations in place were dealt with by whoever
			// committed its outputs, not necessarily in this checkout.
			if slices.Contains(result.UnacceptedDeviations, deviation) {
				child(p.styled(p.warning, "! "), p.styled(p.warning, terminalText("Deviation: "+deviation.Message)))
			} else if result.Listed {
				child("", p.styled(p.muted, terminalText("Deviation: "+deviation.Message)))
			} else {
				child("", p.styled(p.muted, terminalText("Accepted deviation: "+deviation.Message)))
			}
		}

		if findings != nil {
			for _, problem := range unapplied(item, findings[item.resource]) {
				child("", p.styled(p.failure, terminalText(problem)))
			}
		}
	}
}

// unapplied completes a resource's findings with its pending action. Planning
// attributes a shared document's change to one resource; the others still
// need their state named.
func unapplied(item entry, findings []string) []string {
	if !item.changes() || item.action == "" && len(findings) != 0 {
		return findings
	}

	state := "launch settings not applied yet"
	if item.action != "" {
		state = verification.Unapplied(item.action)
	}

	if slices.ContainsFunc(findings, func(finding string) bool { return strings.HasSuffix(finding, state) }) {
		return findings
	}

	return append([]string{state}, findings...)
}

// expand prints a resource's description, attributes and notes through child,
// which places each line below the resource.
func (p *presenter) expand(item entry, child func(lead, text string)) {
	if item.description != "" {
		description := terminalText(item.description)
		if !p.details {
			description = ansi.Truncate(description, max(1, p.terminal.Width-len(margin)-5), "…")
		}

		child("", p.styled(p.muted, description))
	}

	labelWidth := 0

	// Narrow terminals keep the space for values instead of aligning them.
	if p.terminal.Width >= 60 {
		for _, attribute := range item.attributes {
			labelWidth = max(labelWidth, len(attribute.label))
		}
	}

	for _, attribute := range item.attributes {
		child(p.styled(p.muted, fmt.Sprintf("%-*s", labelWidth, attribute.label))+"  ", attribute.value)
	}

	for _, note := range item.notes {
		child(p.styled(p.warning, "! "), terminalText(note))
	}
}

// notices reports undeclared outputs kept because another client still uses
// them, and clients outside the plan whose saved launches it drops.
// --details adds repository conditions that do not change what apply does.
func (p *presenter) notices(result planning.Result) {
	var notices []string

	for _, removed := range result.Removed {
		if len(removed.KeptFor) == 0 {
			continue
		}

		location := removed.Path

		if removed.NativeName != "" {
			location += " (" + removed.NativeName + ")"
		}

		users := make([]string, len(removed.KeptFor))

		for index, id := range removed.KeptFor {
			users[index] = clientName(id)
		}

		notices = append(notices, "Kept "+location+": "+strings.Join(users, ", ")+" still uses it. Only "+clientName(result.Client)+"'s record of it is removed.")
	}

	for _, id := range result.Unlaunched {
		notices = append(notices, clientName(id)+" still starts MCP servers through OpenLune, and their saved launches are dropped; apply "+clientName(id)+" again to update its entries.")
	}

	if p.details {
		notices = append(notices, result.Notices...)
	}

	if len(notices) != 0 {
		p.blank()
	}

	for _, notice := range notices {
		p.note(notice)
	}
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
	if initializer.Inputs != nil && !initializes(initializer) {
		return p.success
	}

	return p.warning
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
		return "failed last time; pass --retry-init " + id
	case initialization.RerunRequired:
		if initializer.Decision == initialization.Rerun {
			return "will rerun (explicitly requested)"
		}
		return "inputs changed; pass --rerun-init " + id
	default:
		if initializer.Requirement == "" {
			return "checked after installation"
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

// checks reports per client whether it can be set up from the manifest and,
// for a listed client, whether the working tree holds its outputs as
// rendered. Deviations are listed with what the client does instead; they are
// not failures, and neither are clients that one checkout cannot set up
// together, nor the notices.
func (p *presenter) checks(result planning.CheckResult) bool {
	passed := true
	stale := false
	width := 0

	for _, check := range result.Clients {
		width = max(width, len(check.Client))
	}

	p.blank()

	for _, check := range result.Clients {
		name := fmt.Sprintf("%-*s  ", width, check.Client)

		switch {
		case check.Err != nil:
			passed = false
			p.problem(name + "rejected: " + check.Err.Error())
		case len(check.Deviations) != 0:
			p.note(name + count(len(check.Deviations), "deviation"))

			for _, deviation := range check.Deviations {
				p.line(margin+strings.Repeat(" ", width+4), terminalText(string(deviation.Resource.Kind)+" "+deviation.Resource.ID+": "+deviation.Message))
			}
		case len(check.Stale) == 0:
			p.done(name + "no deviations")
		}

		if check.Err == nil {
			for _, conflict := range sharedConflicts(check.Conflicts) {
				p.note(name + conflict)
			}
		}

		for _, output := range check.Stale {
			passed, stale = false, true
			location := output.Path
			if output.NativeName != "" {
				location += " entry " + output.NativeName
			}

			state := "differs from the manifest"

			switch {
			case output.Unreadable != nil:
				state = "cannot be read as " + clientName(check.Client) + "'s format: " + output.Unreadable.Error()
			case output.Missing:
				state = "is missing"
			}

			p.problem(name + location + " " + state)
		}
	}

	if len(result.Notices) != 0 {
		p.blank()
	}

	for _, notice := range result.Notices {
		p.note(notice)
	}

	if stale {
		p.blank()
		p.line(margin, p.styled(p.failure, "Committed generated files differ from the manifest."))
		p.hint("Undo direct edits to generated files: change the manifest's sources instead, then run openlune apply and commit the result.")
	}

	return passed
}

// sharedConflicts names, per other client, the declarations both render
// differently into a shared output.
func sharedConflicts(conflicts []planning.SharedConflict) []string {
	resources := make(map[string][]string)

	for _, conflict := range conflicts {
		name := string(conflict.Resource.Kind) + " " + conflict.Resource.ID
		if other := string(conflict.Client); !slices.Contains(resources[other], name) {
			resources[other] = append(resources[other], name)
		}
	}

	var lines []string

	for _, other := range slices.Sorted(maps.Keys(resources)) {
		lines = append(lines, "cannot share a checkout with "+other+": "+strings.Join(resources[other], ", "))
	}

	return lines
}

// deviatingResources names each affected declaration once, in plan order.
func deviatingResources(deviations []adapter.Deviation) []string {
	names := make([]string, len(deviations))

	for index, deviation := range deviations {
		names[index] = string(deviation.Resource.Kind) + " " + deviation.Resource.ID
	}

	return slices.Compact(names)
}

// commandText renders a command line for review. Arguments that are not plain
// words are quoted as Go strings, which also escapes terminal controls.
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
