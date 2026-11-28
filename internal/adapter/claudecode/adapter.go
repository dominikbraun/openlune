// Package claudecode renders project-local native configuration.
//
// File-based agent names and tool selectors follow the native subagent contract;
// Agent(...) restrictions apply only to main-agent execution:
// https://code.claude.com/docs/en/sub-agents
// Read also retrieves background command output:
// https://code.claude.com/docs/en/tools-reference
// Project MCP configuration does not define tools as an exposure filter:
// https://code.claude.com/docs/en/mcp#project-scope
// An explicit tool list reaches skills only when it names Skill:
// https://code.claude.com/docs/en/sub-agents#preload-skills-into-subagents
// mcp__<server>__* in tools grants one server; mcp__* in disallowedTools
// withholds every server:
// https://code.claude.com/docs/en/sub-agents#restrict-which-tools-a-subagent-can-use
// Tool names keep other server names unchanged only for letters, digits,
// hyphens and underscores; replacement is documented for plugin servers only:
// https://code.claude.com/docs/en/mcp
// Path-scoped rules read a paths list of globs from frontmatter:
// https://code.claude.com/docs/en/memory#path-specific-rules
// Skills retain native names, directory aliases and client content expansion:
// https://code.claude.com/docs/en/skills
package claudecode

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

const (
	instructionPath          = "CLAUDE.md"
	alternateInstructionPath = ".claude/CLAUDE.md"
	ruleDirectory            = ".claude/rules/"
	agentDirectory           = ".claude/agents/"
	markdownSuffix           = ".md"
	skillDirectory           = ".claude/skills"
	// skillTool reaches every project, user and plugin skill. An explicit tool
	// list omits it unless named; disallowedTools removes it from inherited tools.
	skillTool = "Skill"
	// mcpPrefix starts every MCP tool name; mcp__* matches them all.
	mcpPrefix = "mcp__"
)

// mcpToolNamePattern matches server names that Claude uses unchanged in tool names.
var mcpToolNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Native tool definitions and mappings are read-only after initialization.
var capabilityTools = []adapter.Tool{
	{
		Name:         "Read",
		Capabilities: []spec.Capability{"files.read"},
	},
	{
		Name:         "Glob",
		Capabilities: []spec.Capability{"files.find"},
	},
	{
		Name:         "Grep",
		Capabilities: []spec.Capability{"files.search"},
	},
	{
		Name:         "Edit",
		Capabilities: []spec.Capability{"files.write"},
	},
	{
		Name:         "Write",
		Capabilities: []spec.Capability{"files.write"},
	},
	{
		Name:         "NotebookEdit",
		Capabilities: []spec.Capability{"files.write"},
	},
	{
		Name:         "WebFetch",
		Capabilities: []spec.Capability{"web.fetch"},
	},
	{
		Name:         "WebSearch",
		Capabilities: []spec.Capability{"web.search"},
	},
	{
		Name:         "Bash",
		Capabilities: []spec.Capability{"shell.exec"},
	},
	{
		Name:         "PowerShell",
		Capabilities: []spec.Capability{"shell.exec"},
	},
	{
		Name:         "Monitor",
		Capabilities: []spec.Capability{"shell.exec"},
	},
	{
		Name:         "Read",
		Capabilities: []spec.Capability{"shell.exec"},
	},
	{
		Name:         "Agent",
		Capabilities: []spec.Capability{"agents.delegate"},
	},
}

type Adapter struct{}

var _ adapter.Adapter = Adapter{}

func (a Adapter) Definition() adapter.Definition {
	return adapter.Definition{
		Client:           client.ClaudeCode,
		InstructionPaths: []string{instructionPath, alternateInstructionPath},
	}
}

func (a Adapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	result := adapter.Compilation{
		Client: a.Definition().Client,
		Agents: make(map[string]adapter.AgentCompilation),
	}

	adapter.CompileInstructions(setup.Instructions, instructionPath, func(id string, instructions spec.Instructions) (artifact.File, string) {
		paths, _ := encodeMetadata(instructions.Paths)

		return artifact.File{
			Path:    ruleDirectory + id + markdownSuffix,
			Content: append([]byte("---\npaths: "+paths+"\n---\n\n"), instructions.Source.Content...),
		}, ""
	}, &result)

	ids := make([]string, 0, len(setup.Agents))

	for agentID := range setup.Agents {
		ids = append(ids, agentID)
	}

	slices.Sort(ids)

	for _, agentID := range ids {
		agent := setup.Agents[agentID]

		if err := spec.ValidateNativeName(agent.Name); err != nil {
			return adapter.Compilation{}, fmt.Errorf("agent %q name: %w", agentID, err)
		}

		if strings.HasPrefix(agent.Name, "-") || strings.ContainsRune(agent.Name, ':') || utf8.RuneCountInString(agent.Name) > 256 {
			return adapter.Compilation{}, fmt.Errorf("agent %q name: Claude Code requires at most 256 characters, no leading hyphen and no colon", agentID)
		}

		model, err := modelSetting(agent.Model)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("agent %q model: %w", agentID, err)
		}

		effort, err := effortSetting(agent.Effort)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("agent %q effort: %w", agentID, err)
		}

		mapping, broadened, err := mapCapabilities(agent.Capabilities)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("claude-code agent %q: %w", agentID, err)
		}

		result.Deviate(spec.AgentKind, agentID, broadened...)

		for _, name := range agent.NativeTools {
			if strings.HasPrefix(strings.TrimSpace(name), mcpPrefix) {
				return adapter.Compilation{}, fmt.Errorf("agent %q nativeTools: MCP or namespace-qualified requests are not supported by native-tool additions: %q; list declared servers in the agent's mcp field", agentID, name)
			}
		}

		for _, selector := range agent.NativeTools {
			name, _, restricted := strings.Cut(strings.TrimSpace(selector), "(")
			if !restricted {
				continue
			}

			var conflicting []spec.Capability

			for _, grant := range mapping.Granted {
				if name == grant.Name || name == "Task" && grant.Name == "Agent" {
					for _, capability := range grant.Capabilities {
						if !slices.Contains(conflicting, capability) {
							conflicting = append(conflicting, capability)
						}
					}
				}
			}

			if len(conflicting) != 0 {
				return adapter.Compilation{}, fmt.Errorf("claude-code agent %q nativeTools %q: portable capabilities %v grant unrestricted access; remove the capabilities and keep the native selector", agentID, selector, conflicting)
			}
		}

		tools, err := adapter.ComposeTools(mapping, agent.NativeTools)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("claude-code agent %q: %w", agentID, err)
		}

		nativeSkill := slices.ContainsFunc(agent.NativeTools, func(selector string) bool {
			name, _, _ := strings.Cut(strings.TrimSpace(selector), "(")

			return name == skillTool
		})

		if agent.Skills != nil && len(agent.Skills) == 0 && nativeSkill {
			return adapter.Compilation{}, fmt.Errorf("claude-code agent %q: skills: [] requests no skills but nativeTools grants %s; remove one of them", agentID, skillTool)
		}

		// A native selector stays as authored; a plain grant would override it.
		if len(agent.Skills) != 0 && !mapping.Inherited && !nativeSkill {
			tools = append(tools, skillTool)
		}

		result.Deviate(spec.AgentKind, agentID, adapter.InheritedMCPDeviation(agent)...)

		if !mapping.Inherited {
			for _, serverID := range agent.MCP {
				name := setup.MCP[serverID].Name

				// Claude documents character replacement only for plugin servers.
				if !mcpToolNamePattern.MatchString(name) {
					return adapter.Compilation{}, fmt.Errorf("claude-code agent %q mcp: server %q has native name %q; an agent grant needs a name of letters, digits, hyphens and underscores only", agentID, serverID, name)
				}

				tools = append(tools, mcpPrefix+name+"__*")
			}
		}

		var disallowed []string

		if mapping.Inherited && agent.Skills != nil && len(agent.Skills) == 0 {
			disallowed = append(disallowed, skillTool)
		}

		if mapping.Inherited && agent.MCP != nil && len(agent.MCP) == 0 {
			disallowed = append(disallowed, mcpPrefix+"*")
		}

		if tools != nil && len(tools) == 0 {
			mapping.Disclosures = append(mapping.Disclosures, "Claude Code can refuse to launch a subagent whose tool list is empty; declare at least one capability if that happens.")
		}

		for _, selector := range agent.NativeTools {
			name, _, restricted := strings.Cut(strings.TrimSpace(selector), "(")
			if restricted && (name == "Agent" || name == "Task") {
				mapping.Disclosures = append(mapping.Disclosures, "Claude Code applies the Agent(...) list only when this agent runs as the main thread (claude --agent); it ignores the list when the agent runs as a subagent.")
				break
			}
		}

		profile := agentProfile{
			Tools:        tools,
			Name:         agent.Name,
			Description:  agent.Description,
			InheritTools: mapping.Inherited,
			Disallowed:   disallowed,
			Model:        model,
			Effort:       effort,
			Instructions: string(agent.Instructions.Content),
		}

		content, err := renderAgent(profile)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("agent %q: %w", agentID, err)
		}

		result.Files = append(result.Files, artifact.File{
			Resource: spec.Resource{
				Kind: spec.AgentKind,
				ID:   agentID,
			},
			Path:    agentDirectory + agentID + markdownSuffix,
			Content: content,
		})
		result.Agents[agentID] = adapter.AgentCompilation{
			NativeName:   agent.Name,
			Description:  agent.Description,
			Capabilities: mapping,
			NativeTools:  slices.Clone(agent.NativeTools),
			Tools:        slices.Clone(tools),
			Skills:       slices.Clone(agent.Skills),
			MCP:          slices.Clone(agent.MCP),
			Model:        model,
			Effort:       effort,
		}
	}

	skillFiles, skills, err := compileSkills(setup.Skills)
	if err != nil {
		return adapter.Compilation{}, err
	}

	result.Files = append(result.Files, skillFiles...)
	result.Skills = skills

	entries, err := compileMCP(setup.MCP)
	if err != nil {
		return adapter.Compilation{}, err
	}

	result.Entries = entries

	if len(setup.MCP) != 0 {
		result.MCP = make(map[string]adapter.MCPCompilation, len(setup.MCP))

		for _, id := range slices.Sorted(maps.Keys(setup.MCP)) {
			server := setup.MCP[id]
			exposure := adapter.MCPCompilation{
				NativeName:  server.Name,
				Tools:       slices.Clone(server.Tools),
				Inherited:   server.Tools == nil,
				Disclosures: append(adapter.HeaderEnvironmentDisclosures("Claude Code", server.HeadersFrom), adapter.PlainEnvironmentDisclosures("Claude Code", adapter.PlainVariables(server))...),
			}

			if server.Tools != nil && !slices.Contains(server.Tools, "*") {
				exposure.Tools = []string{"*"}
				result.Deviate(spec.MCPKind, id, "Claude Code cannot limit this server's tools; every tool the server advertises is exposed.")
			}

			result.MCP[id] = exposure
		}
	}

	return result, nil
}

func modelSetting(value *string) (adapter.Setting, error) {
	if value == nil {
		return adapter.Setting{Inherited: true}, nil
	}

	if strings.TrimSpace(*value) == "" || !utf8.ValidString(*value) || strings.ContainsRune(*value, 0) {
		return adapter.Setting{}, fmt.Errorf("model must contain nonblank UTF-8 text without NUL")
	}

	return adapter.Setting{Value: *value}, nil
}

func effortSetting(value *string) (adapter.Setting, error) {
	if value == nil {
		return adapter.Setting{Inherited: true}, nil
	}

	switch *value {
	case "low", "medium", "high", "xhigh", "max":
		return adapter.Setting{Value: *value}, nil
	default:
		return adapter.Setting{}, fmt.Errorf("unsupported effort %q: expected low, medium, high, xhigh, or max", *value)
	}
}

func mapCapabilities(requested []spec.Capability) (adapter.CapabilityMapping, []string, error) {
	mapping := adapter.CapabilityMapping{
		Requested: slices.Clone(requested),
		Inherited: requested == nil,
	}

	if requested == nil {
		return mapping, nil, nil
	}

	tools, broadened, err := adapter.MapTools(requested, capabilityTools)
	if err != nil {
		return mapping, nil, err
	}

	mapping.Granted = tools

	return mapping, broadened, nil
}

// AllowsNativePath accepts this adapter's instruction files, agent profiles and
// skill files. Named-resource directories use IDs, independently of native names.
// Accepting a path does not grant ownership.
func (a Adapter) AllowsNativePath(name string) bool {
	if name == instructionPath || adapter.AllowsSkillPath(name, skillDirectory) {
		return true
	}

	for _, directory := range []string{agentDirectory, ruleDirectory} {
		base, found := strings.CutPrefix(name, directory)
		base, suffix := strings.CutSuffix(base, markdownSuffix)

		if found && suffix && spec.ValidResourceID(base) {
			return true
		}
	}

	return false
}
