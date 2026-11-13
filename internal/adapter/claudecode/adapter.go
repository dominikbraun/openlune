// Package claudecode renders project-local native configuration.
package claudecode

import (
	"bytes"
	"fmt"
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
	adapterVersion           = "skills-1"
	instructionPath          = "CLAUDE.md"
	alternateInstructionPath = ".claude/CLAUDE.md"
	agentDirectory           = ".claude/agents/"
	agentSuffix              = ".md"
	skillDirectory           = ".claude/skills"
)

var resourceIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

// Native tool definitions and mappings are read-only after initialization.
var (
	readTool = adapter.Tool{
		Name:         "Read",
		Capabilities: []spec.Capability{"files.read"},
	}
	globTool = adapter.Tool{
		Name:         "Glob",
		Capabilities: []spec.Capability{"files.find"},
	}
	grepTool = adapter.Tool{
		Name:         "Grep",
		Capabilities: []spec.Capability{"files.search"},
	}
	capabilityTools = map[spec.Capability][]adapter.Tool{
		"files.read":   {readTool},
		"files.find":   {globTool},
		"files.search": {grepTool},
	}
)

type Adapter struct{}

var _ adapter.Adapter = Adapter{}

func (a Adapter) Definition() adapter.Definition {
	// Leave Compatibility empty until runtime tests cover this client version and context.
	return adapter.Definition{
		Identity: adapter.Identity{
			Client:         client.ClaudeCode,
			AdapterVersion: adapterVersion,
		},
		InstructionPaths: []string{instructionPath, alternateInstructionPath},
	}
}

func (a Adapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	result := adapter.Compilation{
		Identity: a.Definition().Identity,
		Agents:   make(map[string]adapter.AgentCompilation),
		Disclosures: []string{
			"Instructions and agents use documentation-backed rendering; their runtime behavior is unqualified (Claude Code 2.1.318 reference).",
			"Project-local profiles, launched from the repository root; other user/project configuration can affect discovery and execution.",
			"Tool selection is not a filesystem boundary, approval policy, or sandbox. No client is executed by OpenLune.",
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

		mapping, err := mapCapabilities(agent.Capabilities)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("agent %q: %w", agentID, err)
		}

		profile := agentProfile{
			Name:         agent.Name,
			Description:  agent.Description,
			InheritTools: mapping.Inherited,
			Model:        model,
			Effort:       effort,
			Instructions: string(agent.Instructions.Content),
		}

		if !mapping.Inherited {
			profile.Tools = make([]string, 0, len(mapping.Granted))

			for _, tool := range mapping.Granted {
				profile.Tools = append(profile.Tools, tool.Name)
			}
		}

		if !model.Inherited {
			result.Disclosures = append(result.Disclosures, fmt.Sprintf("Agent %s model availability, alias resolution, invocation/environment overrides, and organization fallback remain runtime-dependent.", agentID))
		}

		if !effort.Inherited {
			result.Disclosures = append(result.Disclosures, fmt.Sprintf("Agent %s effort can be overridden by CLAUDE_CODE_EFFORT_LEVEL or invocation settings, and lowered by model or organization limits.", agentID))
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

		for id, server := range setup.MCP {
			result.MCP[id] = adapter.MCPCompilation{
				NativeName: server.Name,
				Tools:      slices.Clone(server.Tools),
				Inherited:  server.Tools == nil,
			}
		}
	}

	if len(entries) != 0 {
		result.Disclosures = append(result.Disclosures,
			"MCP exposure does not grant agents access. Client trust, approvals, other configuration and invocation overrides still apply.",
			"MCP servers launch through saved local OpenLune state; launch never resolves, downloads or initializes.",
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

func mapCapabilities(requested []spec.Capability) (adapter.CapabilityMapping, error) {
	mapping := adapter.CapabilityMapping{
		Requested: slices.Clone(requested),
		Inherited: requested == nil,
	}

	if requested == nil {
		mapping.Disclosures = []string{"Tools inherit client/session defaults, potentially including shell, editing, and MCP access."}

		return mapping, nil
	}

	if len(requested) == 0 {
		return mapping, fmt.Errorf("explicit empty capabilities are not runtime-qualified; Claude Code can refuse zero-tool subagents; omission instead inherits defaults")
	}

	tools, err := adapter.MapTools(requested, capabilityTools, []string{readTool.Name, globTool.Name, grepTool.Name})
	if err != nil {
		return mapping, err
	}

	mapping.Granted = tools
	mapping.Disclosures = []string{
		"Read includes supported file formats (including notebook/image content); search can disclose matching content and filenames.",
		"Native grants shown are the rendered allowlist; client-injected workflow tools and actual runtime enforcement remain unqualified.",
	}

	mapping.Disclosures = append(mapping.Disclosures, "Glob/Grep availability depends on Claude Code's execution context; this profile assumes project-local subagent execution, not forks or teammates.")

	return mapping, nil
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

	return len(base) <= 64 && resourceIDPattern.MatchString(base)
}
