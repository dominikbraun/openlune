// Package claudecode renders project-local native configuration.
//
// File-based agent names and tool selectors follow the native subagent contract;
// Agent(...) restrictions apply only to main-agent execution:
// https://code.claude.com/docs/en/sub-agents
// Read also retrieves background command output:
// https://code.claude.com/docs/en/tools-reference
// Project MCP configuration does not define tools as an exposure filter:
// https://code.claude.com/docs/en/mcp#project-scope
// Skills retain native names, directory aliases and client content expansion:
// https://code.claude.com/docs/en/skills
package claudecode

import (
	"bytes"
	"fmt"
	"maps"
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
	agentDirectory           = ".claude/agents/"
	agentSuffix              = ".md"
	skillDirectory           = ".claude/skills"
)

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
		Disclosures: []string{
			"Configuration checks do not establish client discovery or runtime behavior.",
			"Other client configuration and invocation settings can affect discovery and execution.",
			"Tool selection does not replace client permissions or sandboxing.",
		},
	}

	if setup.Instructions != nil {
		result.Files = append(result.Files, artifact.File{
			Resource: spec.Resource{Kind: spec.InstructionsKind},
			Path:     instructionPath,
			Content:  bytes.Clone(setup.Instructions.Source.Content),
		})
	}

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
			if strings.HasPrefix(strings.TrimSpace(name), "mcp__") {
				return adapter.Compilation{}, fmt.Errorf("agent %q nativeTools: MCP or namespace-qualified requests are not supported by native-tool additions: %q", agentID, name)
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

		if tools != nil && len(tools) == 0 {
			mapping.Disclosures = append(mapping.Disclosures, "Explicit empty tools render tools: []; Claude Code can refuse to launch a subagent whose tool list resolves to no tools.")
		}

		if len(agent.NativeTools) != 0 {
			mapping.Disclosures = append(mapping.Disclosures, "Explicit native tool requests can add access beyond portable capabilities. Claude resolves selectors and filters unavailable tools; a selection resolving to no tools can prevent subagent launch.")
		}

		for _, selector := range agent.NativeTools {
			name, _, restricted := strings.Cut(strings.TrimSpace(selector), "(")
			if restricted && (name == "Agent" || name == "Task") {
				mapping.Disclosures = append(mapping.Disclosures, "Agent(...) restrictions apply only to the main thread launched with claude --agent; Claude ignores the parenthesized agent type list when this profile runs as a subagent.")
				break
			}
		}

		profile := agentProfile{
			Tools:        tools,
			Name:         agent.Name,
			Description:  agent.Description,
			InheritTools: mapping.Inherited,
			Model:        model,
			Effort:       effort,
			Instructions: string(agent.Instructions.Content),
		}

		if !model.Inherited || !effort.Inherited {
			result.Disclosures = append(result.Disclosures, fmt.Sprintf("Agent %s model and effort requests remain subject to client overrides, model availability and organization limits.", agentID))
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
			Path:    agentDirectory + agentID + agentSuffix,
			Content: content,
		})
		result.Agents[agentID] = adapter.AgentCompilation{
			NativeName:   agent.Name,
			Description:  agent.Description,
			Capabilities: mapping,
			NativeTools:  slices.Clone(agent.NativeTools),
			Tools:        slices.Clone(tools),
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
				NativeName: server.Name,
				Tools:      slices.Clone(server.Tools),
				Inherited:  server.Tools == nil,
			}

			if server.Tools != nil && !slices.Contains(server.Tools, "*") {
				exposure.Tools = []string{"*"}
				result.Deviate(spec.MCPKind, id, "Claude Code cannot limit this server's tools; every tool the server advertises is exposed.")
			}

			result.MCP[id] = exposure
		}
	}

	if len(entries) != 0 {
		result.Disclosures = append(result.Disclosures,
			"MCP exposure does not grant agents access. Client trust, approvals, other configuration and invocation overrides still apply.",
			"The client handles MCP startup, connections and authentication.",
		)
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
		mapping.Disclosures = []string{"Tools inherit client/session defaults, potentially including shell, editing, and MCP access."}

		return mapping, nil, nil
	}

	tools, broadened, err := adapter.MapTools(requested, capabilityTools)
	if err != nil {
		return mapping, nil, err
	}

	mapping.Granted = tools
	mapping.Disclosures = []string{
		"Read includes supported file formats (including notebook/image content); search can disclose matching content and filenames.",
		"The rendered allowlist requests tools; the client owns availability and enforcement.",
	}

	mapping.Disclosures = append(mapping.Disclosures, "Glob/Grep availability depends on Claude Code's execution context; this profile assumes project-local subagent execution, not forks or teammates.")

	if slices.Contains(requested, "files.write") {
		mapping.Disclosures = append(mapping.Disclosures, "File changes use Edit (text replacement), Write (creation/overwrite), and NotebookEdit (cell changes, not execution). Editing can reveal existing content. Existing-file changes may require prior reads; request files.read separately. Native approvals, path and format rules still apply.")
	}

	if slices.Contains(requested, "shell.exec") {
		mapping.Disclosures = append(mapping.Disclosures, "Shell execution uses Bash, PowerShell and Monitor where available, with Read for background output files. These tools can read or modify files and access the network beyond separate file or web capabilities; client permissions and sandboxing govern execution. Read also permits supported file reads.")
	}

	if slices.Contains(requested, "agents.delegate") {
		mapping.Disclosures = append(mapping.Disclosures, "Agent delegates with the selected agent profile's own tools and permissions; the caller's tool list does not bound delegated access. Claude defaults to three subagent layers, configurable by the client, and withholds Agent at the depth limit. In interactive sessions with agent teams enabled, named main-thread calls can launch teammates instead. Nested result delivery depends on interactive versus noninteractive execution and fork mode.")
	}

	return mapping, broadened, nil
}

// AllowsNativePath accepts this adapter's instruction file, agent profiles and
// skill files. Named-resource directories use IDs, independently of native names.
// Accepting a path does not grant ownership.
func (a Adapter) AllowsNativePath(name string) bool {
	if name == instructionPath || adapter.AllowsSkillPath(name, skillDirectory) {
		return true
	}

	if !strings.HasPrefix(name, agentDirectory) || !strings.HasSuffix(name, agentSuffix) {
		return false
	}

	base := strings.TrimSuffix(strings.TrimPrefix(name, agentDirectory), agentSuffix)

	return spec.ValidResourceID(base)
}
