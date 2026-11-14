// Package copilotcli renders project-local native configuration.
package copilotcli

import (
	"bytes"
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
	adapterVersion  = "8"
	instructionPath = ".github/copilot-instructions.md"
	agentDirectory  = ".github/agents/"
	agentSuffix     = ".agent.md"
	skillDirectory  = ".github/skills"
)

var resourceIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

// Native tool definitions and mappings are read-only after initialization.
// Both search capabilities map to the same combined native tool.
var (
	readTool = adapter.Tool{
		Name:         "read",
		Capabilities: []spec.Capability{"files.read"},
	}
	searchTool = adapter.Tool{
		Name:         "search",
		Capabilities: []spec.Capability{"files.find", "files.search"},
	}
	editTool = adapter.Tool{
		Name:         "edit",
		Capabilities: []spec.Capability{"files.write"},
	}
	capabilityTools = map[spec.Capability][]adapter.Tool{
		"files.read":   {readTool},
		"files.find":   {searchTool},
		"files.search": {searchTool},
		"files.write":  {editTool},
	}
)

type Adapter struct{}

var _ adapter.Adapter = Adapter{}

func (a Adapter) Definition() adapter.Definition {
	return adapter.Definition{
		Identity: adapter.Identity{
			Client:         client.CopilotCLI,
			AdapterVersion: adapterVersion,
		},
		InstructionPaths: []string{instructionPath},
		Compatibility: []adapter.Compatibility{{
			Resources:        []spec.ResourceKind{spec.MCPKind},
			ClientVersion:    "1.0.83",
			OS:               "darwin",
			Arch:             "arm64",
			ExecutionContext: "Project-root stdio MCP session with an isolated home and local model stub",
			Limitations: []string{
				"Managed Python 3.13.9 smoke server; discovery, initialization, explicit exposure and unchanged repeat apply only.",
				"No paid model call or MCP tool invocation. Instructions, agents and empty tool lists remain runtime-unqualified.",
			},
		}, {
			Resources:        []spec.ResourceKind{spec.MCPKind},
			ClientVersion:    "1.0.112",
			OS:               "linux",
			Arch:             "amd64",
			ExecutionContext: "Debian 12 container under Rosetta amd64 emulation; project-root stdio MCP with an isolated home and local model stub",
			Limitations: []string{
				"Managed Python 3.13.9; fresh apply, initialization, native discovery, explicit exposure, verify and unchanged reuse with mise unavailable.",
				"No paid model call or MCP tool invocation. Other distributions and hardware-native amd64 execution remain unqualified.",
			},
		}, {
			Resources:        []spec.ResourceKind{spec.SkillKind},
			ClientVersion:    "1.0.83",
			OS:               "darwin",
			Arch:             "arm64",
			ExecutionContext: "Project-root skill invocation with an isolated home and local model stub",
			Limitations: []string{
				"repository-notes example with matching native name and resource ID; discovery and body loading through the native skill tool only.",
				"No paid model call, supporting-script execution or model-quality check. Other names, versions and contexts remain unqualified.",
			},
		}},
	}
}

func (a Adapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	result := adapter.Compilation{
		Identity: a.Definition().Identity,
		Agents:   make(map[string]adapter.AgentCompilation),
		Disclosures: []string{
			"Instructions and agents use documentation-backed rendering; their runtime behavior is unqualified (Copilot CLI 1.0.107 reference).",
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
			if strings.Contains(name, "/") {
				return adapter.Compilation{}, fmt.Errorf("agent %q nativeTools: MCP or namespace-qualified requests are not supported by native-tool additions: %q", agentID, name)
			}
		}

		tools, err := adapter.ComposeTools(mapping, agent.NativeTools)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("agent %q: %w", agentID, err)
		}

		if len(agent.NativeTools) != 0 {
			mapping.Disclosures = append(mapping.Disclosures, "Explicit native tool requests can add access beyond portable capabilities. Copilot ignores unknown names; aliases may overlap. Availability and effective tools depend on the client, session and invocation; runtime behavior remains unqualified.")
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

		if !model.Inherited || !effort.Inherited {
			result.Disclosures = append(result.Disclosures, fmt.Sprintf("Agent %s model/effort are native requests. Invocation options, per-call values and subagents settings can override them; unavailable or unsupported requests can fall back to session settings. Model availability, effective effort and runtime behavior remain unqualified.", agentID))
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
			result.MCP[id] = adapter.MCPCompilation{
				NativeName: server.Name,
				Tools:      slices.Clone(server.Tools),
				Inherited:  server.Tools == nil,
			}

			if server.Tools != nil && len(server.Tools) == 0 {
				result.Disclosures = append(result.Disclosures, fmt.Sprintf("MCP server %s: explicit empty MCP exposure renders tools: []; its runtime behavior remains unqualified.", id))
			}
		}
	}

	if len(entries) != 0 {
		result.Disclosures = append(result.Disclosures,
			"MCP discovery, managed stdio launch and explicit exposure were tested with Copilot CLI 1.0.83 on macOS arm64 and 1.0.112 on Debian 12 amd64 under Rosetta emulation, using local model stubs. Other versions and contexts remain unqualified.",
			"MCP exposure does not grant agents access. Client trust, approvals, other configuration and invocation overrides still apply.",
			"MCP servers launch through saved local OpenLune state; launch never resolves, downloads or initializes.",
		)
	}

	return result, nil
}

// modelSetting preserves model requests without guessing provider identifiers or
// querying availability. Copilot resolves them when the agent runs.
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

	tools, err := adapter.MapTools(requested, capabilityTools, []string{readTool.Name, searchTool.Name, editTool.Name})
	if err != nil {
		return mapping, err
	}

	mapping.Granted = tools
	mapping.Disclosures = []string{
		"Native grants shown are the rendered allowlist; client-injected workflow tools and actual runtime enforcement remain unqualified.",
	}

	if len(tools) != 0 {
		mapping.Disclosures = append(mapping.Disclosures, "Read includes supported file formats (including notebook/image content); search can disclose matching content and filenames.")
	}

	if slices.Contains(requested, "files.write") {
		mapping.Disclosures = append(mapping.Disclosures, "File changes include creation and modification through the native edit group; individual edit operations cannot be isolated. Editing can reveal existing content. Client approvals and path rules still apply; runtime behavior is unqualified.")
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
