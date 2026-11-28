// Package copilot renders project-local native configuration.
//
// Native agent aliases and settings follow:
// https://docs.github.com/en/copilot/reference/custom-agents-configuration
// An agent reaches one MCP server's tools through <server>/* in its tool list.
// The grant matches the configured server name, not the form Copilot gives it
// in tool names.
// Repository MCP root-file precedence prevents duplicate same-name registration:
// https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-mcp-servers#adding-per-repository-mcp-servers
// Local MCP entries require a tools list:
// https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#local-server-configuration-fields
// The native VS Code harness reads root mcpServers; JetBrains CLI sessions also
// need .github/mcp.json:
// https://code.visualstudio.com/docs/agents/reference/mcp-configuration
// https://github.blog/changelog/2026-07-07-codex-as-agent-provider-and-agentic-enhancements-in-jetbrains-ides/
// Path-specific instructions read comma-separated globs from applyTo:
// https://docs.github.com/en/copilot/how-tos/configure-custom-instructions/add-repository-instructions
// Skills preserve supporting files and native metadata:
// https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference#skills-reference
package copilot

import (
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
	instructionPath            = ".github/copilot-instructions.md"
	scopedInstructionDirectory = ".github/instructions/"
	scopedInstructionSuffix    = ".instructions.md"
	agentDirectory             = ".github/agents/"
	agentSuffix                = ".agent.md"
	skillDirectory             = ".github/skills"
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
	}

	adapter.CompileInstructions(setup.Instructions, instructionPath, func(id string, instructions spec.Instructions) (artifact.File, string) {
		applyTo, expressible := adapter.CommaSeparatedPaths(instructions.Paths)
		if !expressible {
			return artifact.File{}, "Copilot splits applyTo at commas and cannot express a pattern that contains one; these instructions are not applied."
		}

		applyTo, _ = encodeMetadata(applyTo)

		return artifact.File{
			Path:    scopedInstructionDirectory + id + scopedInstructionSuffix,
			Content: append([]byte("---\napplyTo: "+applyTo+"\n---\n\n"), instructions.Source.Content...),
		}, ""
	}, &result)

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
				return adapter.Compilation{}, fmt.Errorf("agent %q nativeTools: MCP or namespace-qualified requests are not supported by native-tool additions: %q; list declared servers in the agent's mcp field", agentID, name)
			}
		}

		tools, err := adapter.ComposeTools(mapping, agent.NativeTools)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("copilot agent %q: %w", agentID, err)
		}

		result.Deviate(spec.AgentKind, agentID, adapter.InheritedMCPDeviation(agent)...)

		// Inherited tools already include every server; nothing withholds them.
		if !mapping.Inherited {
			for _, serverID := range agent.MCP {
				tools = append(tools, setup.MCP[serverID].Name+"/*")
			}
		} else if agent.MCP != nil && len(agent.MCP) == 0 {
			result.Deviate(spec.AgentKind, agentID, "Copilot cannot withhold MCP servers from an agent that inherits its tools; this agent can use every MCP server.")
		}

		if agent.Skills != nil && len(agent.Skills) == 0 {
			result.Deviate(spec.AgentKind, agentID, "Copilot keeps its skill tool available to every custom agent; this agent can still invoke skills.")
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

		for id, server := range setup.MCP {
			result.MCP[id] = adapter.MCPCompilation{
				NativeName:  server.Name,
				Tools:       slices.Clone(server.Tools),
				Inherited:   server.Tools == nil,
				Disclosures: append(adapter.HeaderEnvironmentDisclosures("Copilot", server.HeadersFrom), adapter.PlainEnvironmentDisclosures("Copilot", adapter.PlainVariables(server))...),
			}
		}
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

	if base, found := strings.CutPrefix(name, scopedInstructionDirectory); found {
		base, suffix := strings.CutSuffix(base, scopedInstructionSuffix)

		return suffix && spec.ValidResourceID(base)
	}

	if !strings.HasPrefix(name, agentDirectory) || !strings.HasSuffix(name, agentSuffix) {
		return false
	}

	base := strings.TrimSuffix(strings.TrimPrefix(name, agentDirectory), agentSuffix)

	return spec.ValidResourceID(base) && agentFilenamePattern.MatchString(base)
}
