// Package copilot renders project-local native configuration.
//
// Native agent aliases and settings follow:
// https://docs.github.com/en/copilot/reference/custom-agents-configuration
// Repository MCP root-file precedence prevents duplicate same-name registration:
// https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-mcp-servers#adding-per-repository-mcp-servers
// Local MCP entries require a tools list:
// https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#local-server-configuration-fields
// The native VS Code harness reads root mcpServers; JetBrains CLI sessions also
// need .github/mcp.json:
// https://code.visualstudio.com/docs/agents/reference/mcp-configuration
// https://github.blog/changelog/2026-07-07-codex-as-agent-provider-and-agentic-enhancements-in-jetbrains-ides/
// Skills preserve supporting files and native metadata:
// https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#skills-reference
package copilot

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
	instructionPath = ".github/copilot-instructions.md"
	agentDirectory  = ".github/agents/"
	agentSuffix     = ".agent.md"
	skillDirectory  = ".github/skills"
)

// Native tool definitions and mappings are read-only after initialization.
// Combined tools require every capability in their footprint.
var capabilityTools = []adapter.Tool{
	{
		Name:         "read",
		Capabilities: []spec.Capability{"files.read"},
	},
	{
		Name:         "search",
		Capabilities: []spec.Capability{"files.find", "files.search"},
	},
	{
		Name:         "edit",
		Capabilities: []spec.Capability{"files.write"},
	},
	{
		Name:         "web_fetch",
		Capabilities: []spec.Capability{"web.fetch"},
	},
	{
		Name:         "web",
		Capabilities: []spec.Capability{"web.fetch", "web.search"},
	},
	{
		Name:         "execute",
		Capabilities: []spec.Capability{"shell.exec"},
	},
	{
		Name:         "agent",
		Capabilities: []spec.Capability{"agents.delegate"},
	},
}

var agentFilenamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

type Adapter struct{}

var _ adapter.Adapter = Adapter{}

func (a Adapter) Definition() adapter.Definition {
	return adapter.Definition{
		Client:           client.Copilot,
		InstructionPaths: []string{instructionPath},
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

		if !agentFilenamePattern.MatchString(agentID) {
			return adapter.Compilation{}, fmt.Errorf("Copilot agent %q: profile filenames permit only letters, digits, dots, hyphens and underscores", agentID)
		}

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

		mapping, broadened, err := mapCapabilities(agent.Capabilities)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("copilot agent %q: %w", agentID, err)
		}

		result.Deviate(spec.AgentKind, agentID, broadened...)

		for _, name := range agent.NativeTools {
			if strings.Contains(name, "/") {
				return adapter.Compilation{}, fmt.Errorf("agent %q nativeTools: MCP or namespace-qualified requests are not supported by native-tool additions: %q", agentID, name)
			}
		}

		tools, err := adapter.ComposeTools(mapping, agent.NativeTools)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("copilot agent %q: %w", agentID, err)
		}

		if len(agent.NativeTools) != 0 {
			mapping.Disclosures = append(mapping.Disclosures, "Explicit native tool requests can add access beyond portable capabilities. Copilot resolves aliases and ignores unknown names.")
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
			return adapter.Compilation{}, fmt.Errorf("copilot agent %q: %w", agentID, err)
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
			result.Disclosures = append(result.Disclosures, fmt.Sprintf("Agent %s model and effort requests can be overridden by the client; unavailable settings can fall back to session defaults.", agentID))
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
			"The client handles MCP startup, connections and authentication.",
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

	// Agent configuration accepts a string; the client resolves model-specific
	// effort settings. Command-line option enums do not constrain this field.
	if strings.TrimSpace(*value) == "" || !utf8.ValidString(*value) || strings.ContainsRune(*value, 0) {
		return adapter.Setting{}, fmt.Errorf("effort must contain nonblank UTF-8 text without NUL")
	}

	return adapter.Setting{Value: *value}, nil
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
		"The rendered allowlist requests tools; the client owns availability and enforcement.",
	}

	if slices.Contains(requested, "files.read") || slices.Contains(requested, "files.find") || slices.Contains(requested, "files.search") {
		mapping.Disclosures = append(mapping.Disclosures, "Read includes supported file formats (including notebook/image content); search can disclose matching content and filenames.")
	}

	if slices.Contains(requested, "files.write") {
		mapping.Disclosures = append(mapping.Disclosures, "File changes include creation and modification through the native edit group; individual edit operations cannot be isolated. Editing can reveal existing content. Client approvals and path rules still apply.")
	}

	if slices.Contains(requested, "web.fetch") {
		mapping.Disclosures = append(mapping.Disclosures, "Web tools fetch remote content; the combined web alias also enables web search when requested. Availability, network permissions and sandbox rules remain client-owned.")
	}

	if slices.Contains(requested, "shell.exec") {
		mapping.Disclosures = append(mapping.Disclosures, "Shell execution can read or modify files and access the network beyond the portable file and web selections. Client permissions, approvals and sandbox rules still apply.")
	}

	if slices.Contains(requested, "agents.delegate") {
		mapping.Disclosures = append(mapping.Disclosures, "Delegation invokes agents with their own profiles and tool access, rather than restricting children to the caller's tools. The client enforces nesting depth and concurrency limits; at the depth limit children cannot spawn further agents, and at the concurrency limit new requests are rejected until an agent completes.")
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

	return spec.ValidResourceID(base) && agentFilenamePattern.MatchString(base)
}
