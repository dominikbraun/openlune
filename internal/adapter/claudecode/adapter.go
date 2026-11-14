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
	adapterVersion           = "6"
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
	editTool = adapter.Tool{
		Name:         "Edit",
		Capabilities: []spec.Capability{"files.write"},
	}
	writeTool = adapter.Tool{
		Name:         "Write",
		Capabilities: []spec.Capability{"files.write"},
	}
	notebookEditTool = adapter.Tool{
		Name:         "NotebookEdit",
		Capabilities: []spec.Capability{"files.write"},
	}
	capabilityTools = map[spec.Capability][]adapter.Tool{
		"files.read":   {readTool},
		"files.find":   {globTool},
		"files.search": {grepTool},
		"files.write":  {editTool, writeTool, notebookEditTool},
	}
)

type Adapter struct{}

var _ adapter.Adapter = Adapter{}

func (a Adapter) Definition() adapter.Definition {
	return adapter.Definition{
		Identity: adapter.Identity{
			Client:         client.ClaudeCode,
			AdapterVersion: adapterVersion,
		},
		InstructionPaths: []string{instructionPath, alternateInstructionPath},
		Compatibility: []adapter.Compatibility{{
			Resources:        []spec.ResourceKind{spec.MCPKind},
			ClientVersion:    "2.1.325",
			OS:               "linux",
			Arch:             "amd64",
			ExecutionContext: "Debian 12 container under Rosetta amd64 emulation; isolated project and home; public mcp get health check",
			Limitations: []string{
				"Managed Python 3.13.9; fresh apply, initialization, inherited-exposure MCP connection, initialize/tools/list, verify and unchanged reuse with mise unavailable.",
				"No model request or MCP tool invocation. Model-visible availability, instructions, agents, other distributions and hardware-native amd64 execution remain unqualified.",
			},
		}},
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

		for _, name := range agent.NativeTools {
			if strings.HasPrefix(strings.TrimSpace(name), "mcp__") {
				return adapter.Compilation{}, fmt.Errorf("agent %q nativeTools: MCP or namespace-qualified requests are not supported by native-tool additions: %q", agentID, name)
			}
		}

		tools, err := adapter.ComposeTools(mapping, agent.NativeTools)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("agent %q: %w", agentID, err)
		}

		if tools != nil && len(tools) == 0 {
			return adapter.Compilation{}, fmt.Errorf("agent %q: explicit empty capabilities are not runtime-qualified; Claude Code can refuse zero-tool subagents; omission instead inherits defaults", agentID)
		}

		if len(agent.NativeTools) != 0 {
			mapping.Disclosures = append(mapping.Disclosures, "Explicit native tool requests can add access beyond portable capabilities. Claude filters unavailable tools by model, session and foreground/background context, even when listed; a list resolving to zero tools can prevent launch. Native selectors are client-owned; runtime behavior remains unqualified.")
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

	tools, err := adapter.MapTools(requested, capabilityTools, []string{readTool.Name, globTool.Name, grepTool.Name, editTool.Name, writeTool.Name, notebookEditTool.Name})
	if err != nil {
		return mapping, err
	}

	mapping.Granted = tools
	mapping.Disclosures = []string{
		"Read includes supported file formats (including notebook/image content); search can disclose matching content and filenames.",
		"Native grants shown are the rendered allowlist; client-injected workflow tools and actual runtime enforcement remain unqualified.",
	}

	mapping.Disclosures = append(mapping.Disclosures, "Glob/Grep availability depends on Claude Code's execution context; this profile assumes project-local subagent execution, not forks or teammates.")

	if slices.Contains(requested, "files.write") {
		mapping.Disclosures = append(mapping.Disclosures, "File changes use Edit (text replacement), Write (creation/overwrite), and NotebookEdit (cell changes, not execution). Editing can reveal existing content. Existing-file changes may require prior reads; request files.read separately. Native approvals, path and format rules still apply; runtime behavior is unqualified.")
	}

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
