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
package antigravity

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

const skillDirectory = ".agents/skills"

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

func (Adapter) Definition() adapter.Definition {
	return adapter.Definition{
		Client:           client.Antigravity,
		InstructionPaths: []string{"AGENTS.md", "GEMINI.md", ".agents/AGENTS.md", ".agents/GEMINI.md"},
	}
}

func (a Adapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	result := adapter.Compilation{
		Client: a.Definition().Client,
		Agents: make(map[string]adapter.AgentCompilation),
	}

	// Glob-activated rules are not rendered until their documented form is
	// confirmed for the CLI and App.
	adapter.CompileInstructions(setup.Instructions, "AGENTS.md", func(string, spec.Instructions) (artifact.File, string) {
		return artifact.File{}, "OpenLune does not render Antigravity glob rules; these instructions are not applied."
	}, &result)

	for _, id := range slices.Sorted(maps.Keys(setup.Agents)) {
		agent := setup.Agents[id]
		if err := spec.ValidateNativeName(agent.Name); err != nil {
			return adapter.Compilation{}, fmt.Errorf("antigravity agent %q name: %w", id, err)
		}

		if agent.Effort != nil {
			result.Deviate(spec.AgentKind, id, "Antigravity custom agents have no effort setting; the declared effort is not applied.")
		}

		model := adapter.Setting{Inherited: agent.Model == nil}
		if agent.Model != nil {
			if err := spec.ValidateNativeName(*agent.Model); err != nil {
				return adapter.Compilation{}, fmt.Errorf("antigravity agent %q model: %w", id, err)
			}

			// The Markdown loader accepts model tiers, not the SDK's arbitrary
			// model names. Validate as the native parser does; keep authored text.
			switch strings.ToLower(strings.TrimSpace(*agent.Model)) {
			case "inherit", "flash_lite", "flash", "pro":
			default:
				return adapter.Compilation{}, fmt.Errorf("antigravity agent %q model: unknown model tier %q; expected inherit, flash_lite, flash or pro", id, *agent.Model)
			}

			model.Value = *agent.Model
		}

		mapping := adapter.CapabilityMapping{
			Requested: slices.Clone(agent.Capabilities),
			Inherited: agent.Capabilities == nil,
		}

		if !mapping.Inherited {
			tools, broadened, err := adapter.MapTools(agent.Capabilities, capabilityTools)
			if err != nil {
				return adapter.Compilation{}, fmt.Errorf("antigravity agent %q: %w", id, err)
			}

			mapping.Granted = tools
			result.Deviate(spec.AgentKind, id, broadened...)
		}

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

		content := []byte("---\nname: " + jsonValue(agent.Name) + "\ndescription: " + jsonValue(agent.Description) + "\nsubagent: true\n")
		if !mapping.Inherited {
			content = append(content, []byte("tools: "+jsonValue(tools)+"\nexcludeDefaultComponents: true\n")...)
		}

		if grantsMCP {
			content = append(content, []byte("inheritMcp: true\n")...)
		} else if !mapping.Inherited || agent.MCP != nil && len(agent.MCP) == 0 {
			content = append(content, []byte("inheritMcp: false\n")...)
		}

		if !model.Inherited {
			content = append(content, []byte("model: "+jsonValue(model.Value)+"\n")...)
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

	for id, skill := range skills {
		skill.InvocationNames = []string{skill.Metadata.Name}
		skills[id] = skill
	}

	result.Files = append(result.Files, files...)
	result.Skills = skills
	if err := compileMCP(setup.MCP, &result); err != nil {
		return adapter.Compilation{}, err
	}

	return result, nil
}

func jsonValue(value any) string {
	encoded, _ := json.Marshal(value)

	return string(encoded)
}

func (Adapter) AllowsNativePath(name string) bool {
	if name == "AGENTS.md" || adapter.AllowsSkillPath(name, skillDirectory) {
		return true
	}

	base, found := strings.CutPrefix(name, ".agents/agents/")
	base, suffix := strings.CutSuffix(base, ".md")

	return found && suffix && spec.ValidResourceID(base)
}

func (Adapter) AllowsSkillFile(name, resourceID string) bool {
	return adapter.AllowsSkillPath(name, skillDirectory) && strings.HasPrefix(name, skillDirectory+"/"+resourceID+"/")
}
