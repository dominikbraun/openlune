// Package antigravity renders project configuration for Antigravity CLI and App.
//
// CLI/App share discovery locations and precedence:
// https://antigravity.google/docs/customization-discovery/
// Markdown profiles use native model tiers and explicit tools, with mandatory
// collaboration control and optional exclusion of default components and
// inherited MCP servers:
// https://antigravity.google/docs/subagents/
// https://antigravity.google/docs/build-plugins/#subagents
// https://antigravity.google/docs/hooks/#supported-tools
// Retired default file tools remain documented for explicit custom-agent lists:
// https://antigravity.google/docs/changelog/
// MCP HTTP uses serverUrl, not httpUrl; empty enabledTools exposes all tools:
// https://antigravity.google/docs/mcp/
// Skills use the shared .agents/skills location:
// https://antigravity.google/docs/skills/
// Workspace rules are .md children of .agents/rules with YAML frontmatter;
// glob rules list comma-separated patterns, invalid frontmatter discards the
// rule silently and a file over 24,000 bytes is truncated:
// https://antigravity.google/docs/rules
package antigravity

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

const (
	ruleDirectory  = ".agents/rules/"
	skillDirectory = ".agents/skills"

	// ruleSizeLimit is the number of bytes Antigravity reads from a rule file.
	ruleSizeLimit = 24000
)

// Native selectors keep portable capabilities separate; shell and delegation
// reach beyond the files and agents a profile otherwise names.
var capabilityTools = []adapter.Tool{
	{
		Name:         "view_file",
		Capabilities: []spec.Capability{"files.read"},
	},
	{
		Name:         "list_dir",
		Capabilities: []spec.Capability{"files.find"},
	},
	{
		Name:         "find_by_name",
		Capabilities: []spec.Capability{"files.find"},
	},
	{
		Name:         "grep_search",
		Capabilities: []spec.Capability{"files.search"},
	},
	{
		Name:         "write_to_file",
		Capabilities: []spec.Capability{"files.write"},
	},
	{
		Name:         "replace_file_content",
		Capabilities: []spec.Capability{"files.write"},
	},
	{
		Name:         "multi_replace_file_content",
		Capabilities: []spec.Capability{"files.write"},
	},
	{
		Name:         "read_url_content",
		Capabilities: []spec.Capability{"web.fetch"},
	},
	{
		Name:         "search_web",
		Capabilities: []spec.Capability{"web.search"},
	},
	{
		Name:         "run_command",
		Capabilities: []spec.Capability{"shell.exec"},
	},
	{
		Name:         "invoke_subagent",
		Capabilities: []spec.Capability{"agents.delegate"},
	},
	{
		Name:         "manage_subagents",
		Capabilities: []spec.Capability{"agents.delegate"},
	},
}

type Adapter struct{}

var _ adapter.Adapter = Adapter{}

func (Adapter) Client() client.ID {
	return client.Antigravity
}

func (a Adapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	result := adapter.Compilation{
		Client: a.Client(),
		Agents: make(map[string]adapter.AgentCompilation),
	}

	adapter.CompileInstructions(setup.Instructions, "AGENTS.md", func(id string, instructions spec.Instructions) (artifact.File, string) {
		globs, expressible := adapter.CommaSeparatedPaths(instructions.Paths)
		if !expressible {
			return artifact.File{}, "Antigravity splits globs at commas and cannot express a pattern that contains one; these instructions are not applied."
		}

		// Quoting keeps a leading * from reading as a YAML alias.
		content := append([]byte("---\ntrigger: glob\nglobs: "+adapter.FrontmatterValue(globs)+"\n---\n\n"), instructions.Source.Content...)
		if len(content) > ruleSizeLimit {
			return artifact.File{}, fmt.Sprintf("Antigravity truncates rule files over %d bytes and this rule exceeds that; these instructions are not applied.", ruleSizeLimit)
		}

		return artifact.File{
			Path:    ruleDirectory + id + ".md",
			Content: content,
		}, ""
	}, &result)

	for _, id := range slices.Sorted(maps.Keys(setup.Agents)) {
		agent := setup.Agents[id]

		if agent.Effort != nil {
			result.Deviate(spec.AgentKind, id, "Antigravity custom agents have no effort setting; the declared effort is not applied.")
		}

		model := adapter.Setting{Inherited: agent.Model == nil}
		if agent.Model != nil {
			// The Markdown loader accepts model tiers, not the SDK's arbitrary
			// model names. Validate as the native parser does; keep authored text.
			switch strings.ToLower(strings.TrimSpace(*agent.Model)) {
			case "inherit", "flash_lite", "flash", "pro":
			default:
				return adapter.Compilation{}, fmt.Errorf("antigravity agent %q model: unknown model tier %q; expected inherit, flash_lite, flash or pro", id, *agent.Model)
			}

			model.Value = *agent.Model
		}

		mapping, broadened, err := adapter.MapCapabilities(agent.Capabilities, capabilityTools)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("antigravity agent %q: %w", id, err)
		}

		result.Deviate(spec.AgentKind, id, broadened...)

		for _, tool := range agent.NativeTools {
			if strings.HasPrefix(strings.TrimSpace(tool), "mcp_") || tool == "call_mcp_tool" || tool == "read_resource" || tool == "list_resources" {
				return adapter.Compilation{}, fmt.Errorf("antigravity agent %q nativeTools: MCP access is outside native-tool additions: %q; list declared servers in the agent's mcp field", id, tool)
			}
		}

		tools, err := adapter.ComposeTools(mapping, agent.NativeTools)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("antigravity agent %q: %w", id, err)
		}

		// There is no skill tool: an explicit tool list reaches skills only by
		// reading their files.
		if len(agent.Skills) != 0 && !mapping.Inherited && !slices.Contains(tools, "view_file") {
			tools = append(tools, "view_file")
			result.Deviate(spec.AgentKind, id, "Antigravity agents reach skills only by reading files; \"view_file\" is added and also grants files.read.")
		}

		if slices.Contains(agent.Capabilities, "web.fetch") {
			mapping.Disclosures = append(mapping.Disclosures, "Antigravity may not offer read_url_content to custom agents, leaving this agent unable to fetch URLs.")
		}

		// inheritMcp is the only switch for an agent's MCP access, and it is all
		// or nothing: every server of the session, or none.
		//
		//   tools      mcp      inheritMcp   reaches
		//   inherited  omitted  (default)    every server
		//   inherited  listed   (default)    every server, a deviation
		//   inherited  []       false        none
		//   explicit   omitted  false        none
		//   explicit   listed   true         every server, a deviation
		//   explicit   []       false        none
		//
		// An explicit tool list excludes MCP unless the agent lists servers, so
		// only that case needs true; the listed tools stay as they are.
		grantsMCP := !mapping.Inherited && len(agent.MCP) != 0

		// A list never narrows access to its servers. That deviates even when
		// it names every declared server: the session can hold servers the
		// setup does not declare. InheritedMCPDeviation covers inherited tools.
		if grantsMCP {
			result.Deviate(spec.AgentKind, id, "Antigravity grants MCP servers to an agent all or nothing; this agent can use every MCP server of the session, not only the listed ones.")
		}

		result.Deviate(spec.AgentKind, id, adapter.InheritedMCPDeviation(agent)...)

		content := []byte("---\nname: " + adapter.FrontmatterValue(agent.Name) + "\ndescription: " + adapter.FrontmatterValue(agent.Description) + "\nsubagent: true\n")
		if !mapping.Inherited {
			content = append(content, []byte("tools: "+adapter.FrontmatterValue(tools)+"\nexcludeDefaultComponents: true\n")...)
		}

		if grantsMCP {
			content = append(content, []byte("inheritMcp: true\n")...)
		} else if !mapping.Inherited || agent.MCP != nil && len(agent.MCP) == 0 {
			content = append(content, []byte("inheritMcp: false\n")...)
		}

		if !model.Inherited {
			content = append(content, []byte("model: "+adapter.FrontmatterValue(model.Value)+"\n")...)
		}

		content = append(content, []byte("---\n\n")...)
		content = append(content, agent.Instructions.Content...)
		result.Files = append(result.Files, artifact.File{
			Resource: spec.Resource{
				Kind: spec.AgentKind,
				ID:   id,
			},
			Path:    ".agents/agents/" + id + ".md",
			Content: content,
		})
		result.Agents[id] = adapter.AgentCompilation{
			NativeName:   agent.Name,
			Description:  agent.Description,
			Capabilities: mapping,
			NativeTools:  slices.Clone(agent.NativeTools),
			Tools:        tools,
			Skills:       slices.Clone(agent.Skills),
			MCP:          slices.Clone(agent.MCP),
			Model:        model,
			Effort:       adapter.Setting{Inherited: true},
		}
	}

	files, skills, err := adapter.CompileSkills(setup.Skills, skillDirectory)
	if err != nil {
		return adapter.Compilation{}, fmt.Errorf("antigravity: %w", err)
	}

	result.Files = append(result.Files, files...)
	result.Skills = skills
	if err := compileMCP(setup.MCP, &result); err != nil {
		return adapter.Compilation{}, err
	}

	return result, nil
}

func (Adapter) AllowsNativePath(name string) bool {
	if name == "AGENTS.md" || adapter.AllowsSkillPath(name, skillDirectory) {
		return true
	}

	if base, found := strings.CutPrefix(name, ruleDirectory); found {
		base, suffix := strings.CutSuffix(base, ".md")

		return suffix && spec.ValidResourceID(base)
	}

	base, found := strings.CutPrefix(name, ".agents/agents/")
	base, suffix := strings.CutSuffix(base, ".md")

	return found && suffix && spec.ValidResourceID(base)
}

func (Adapter) AllowsSkillFile(name, resourceID string) bool {
	return adapter.AllowsSkillPath(name, skillDirectory) && strings.HasPrefix(name, skillDirectory+"/"+resourceID+"/")
}
