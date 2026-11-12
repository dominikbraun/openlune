// Package copilotcli renders project-local native configuration.
package copilotcli

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

const (
	adapterVersion  = "mcp-1"
	instructionPath = ".github/copilot-instructions.md"
	agentDirectory  = ".github/agents/"
	agentSuffix     = ".agent.md"
)

var nativeNamePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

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
	capabilityTools = map[spec.Capability][]adapter.Tool{
		"files.read":   {readTool},
		"files.find":   {searchTool},
		"files.search": {searchTool},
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

		if agent.Model != nil || agent.Effort != nil {
			return adapter.Compilation{}, fmt.Errorf("agent %q: explicit model/effort is not qualified for %s; omit to inherit or use a qualified future adapter", agentID, client.CopilotCLI)
		}

		mapping, err := mapCapabilities(agent.Capabilities)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("agent %q: %w", agentID, err)
		}

		profile := agentProfile{
			Name:         agent.Name,
			Description:  agent.Description,
			InheritTools: mapping.Inherited,
			Instructions: string(agent.Instructions.Content),
		}

		if !mapping.Inherited {
			profile.Tools = make([]string, 0, len(mapping.Granted))

			for _, tool := range mapping.Granted {
				profile.Tools = append(profile.Tools, tool.Name)
			}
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
			Path:    agentDirectory + agent.Name + agentSuffix,
			Content: content,
		})
		result.Agents[agentID] = adapter.AgentCompilation{
			Capabilities: mapping,
			Model:        adapter.Setting{Inherited: true},
			Effort:       adapter.Setting{Inherited: true},
		}
	}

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
			"MCP discovery, managed stdio launch and explicit exposure were tested with Copilot CLI 1.0.83 on macOS arm64 against a local model stub. Other versions and contexts remain unqualified.",
			"MCP exposure does not grant agents access. Client trust, approvals, other configuration and invocation overrides still apply.",
			"MCP servers launch through saved local OpenLune state; launch never resolves, downloads or initializes.",
		)
	}

	return result, nil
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
		return mapping, fmt.Errorf("explicit empty capabilities are not runtime-qualified for Copilot CLI; omission instead inherits defaults")
	}

	tools, err := adapter.MapTools(requested, capabilityTools, []string{readTool.Name, searchTool.Name})
	if err != nil {
		return mapping, err
	}

	mapping.Granted = tools
	mapping.Disclosures = []string{
		"Read includes supported file formats (including notebook/image content); search can disclose matching content and filenames.",
		"Native grants shown are the rendered allowlist; client-injected workflow tools and actual runtime enforcement remain unqualified.",
	}

	return mapping, nil
}

// AllowsNativePath accepts only this adapter's instruction file and named agent
// profiles. Accepting a path does not grant ownership.
func (a Adapter) AllowsNativePath(name string) bool {
	if name == instructionPath {
		return true
	}

	if !strings.HasPrefix(name, agentDirectory) || !strings.HasSuffix(name, agentSuffix) {
		return false
	}

	base := strings.TrimSuffix(strings.TrimPrefix(name, agentDirectory), agentSuffix)

	return len(base) <= 64 && nativeNamePattern.MatchString(base)
}
