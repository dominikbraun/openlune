// Package codex renders repository configuration shared by Codex CLI and Desktop.
//
// Custom agents inherit parent tools; feature-disable controls cannot represent
// portable tool allowlists or native additions:
// https://learn.chatgpt.com/docs/agent-configuration/subagents
// Effort availability belongs to the selected model and client:
// https://learn.chatgpt.com/docs/config-file/config-reference
// Trusted project MCP configuration and enabled_tools are shared by CLI/Desktop:
// https://learn.chatgpt.com/docs/extend/mcp?surface=cli
// Repository skills share .agents/skills and retain native invocation behavior:
// https://learn.chatgpt.com/docs/build-skills
package codex

import (
	"bytes"
	"encoding/json"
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
	"github.com/pelletier/go-toml/v2"
)

const (
	instructionPath = "AGENTS.md"
	agentDirectory  = ".codex/agents/"
	skillDirectory  = ".agents/skills"
	mcpPath         = ".codex/config.toml"
)

var (
	mcpNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_:@/.-]+$`)
)

type Adapter struct{}

var _ adapter.Adapter = Adapter{}

func (Adapter) Definition() adapter.Definition {
	return adapter.Definition{
		Client:           client.Codex,
		InstructionPaths: []string{instructionPath, "AGENTS.override.md"},
	}
}

func (a Adapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	result := adapter.Compilation{
		Client: a.Definition().Client,
		Agents: make(map[string]adapter.AgentCompilation),
		Disclosures: []string{
			"Configuration checks do not establish Codex CLI or Desktop discovery or runtime behavior.",
			"Codex loads project configuration only for trusted projects; parent configuration, managed policies and invocation settings can affect discovery and execution.",
			"AGENTS.override.md takes precedence over AGENTS.md; nested instructions and the configured instruction-size limit can affect the loaded content.",
		},
	}

	if setup.Instructions != nil {
		result.Files = append(result.Files, artifact.File{
			Resource: spec.Resource{Kind: spec.InstructionsKind},
			Path:     instructionPath,
			Content:  bytes.Clone(setup.Instructions.Source.Content),
		})
	}

	for _, id := range slices.Sorted(maps.Keys(setup.Agents)) {
		agent := setup.Agents[id]
		if err := spec.ValidateNativeName(agent.Name); err != nil {
			return adapter.Compilation{}, fmt.Errorf("Codex agent %q name: %w", id, err)
		}

		if agent.Capabilities != nil || len(agent.NativeTools) != 0 {
			return adapter.Compilation{}, fmt.Errorf("Codex agent %q: explicit capabilities and nativeTools cannot be represented by Codex's custom-agent feature controls; omit capabilities to inherit the parent tool surface", id)
		}

		model, err := nativeSetting(agent.Model)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("Codex agent %q model: %w", id, err)
		}

		effort, err := nativeSetting(agent.Effort)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("Codex agent %q effort: %w", id, err)
		}

		native := map[string]any{
			"name":                   agent.Name,
			"description":            agent.Description,
			"developer_instructions": string(agent.Instructions.Content),
		}
		if !model.Inherited {
			native["model"] = model.Value
		}

		if !effort.Inherited {
			native["model_reasoning_effort"] = effort.Value
		}

		content, err := toml.Marshal(native)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("Codex agent %q: %w", id, err)
		}

		result.Files = append(result.Files, artifact.File{
			Resource: spec.Resource{
				Kind: spec.AgentKind,
				ID:   id,
			},
			Path:    agentDirectory + id + ".toml",
			Content: content,
		})
		result.Agents[id] = adapter.AgentCompilation{
			NativeName:  agent.Name,
			Description: agent.Description,
			Capabilities: adapter.CapabilityMapping{
				Inherited: true,
				Disclosures: []string{
					"Codex custom agents inherit parent tools, permissions, provider, skills and MCP servers; this profile does not restrict that access.",
				},
			},
			Model:  model,
			Effort: effort,
		}
	}

	files, skills, err := adapter.CompileSkills(setup.Skills, skillDirectory)
	if err != nil {
		return adapter.Compilation{}, fmt.Errorf("Codex: %w", err)
	}

	for id, skill := range skills {
		skill.InvocationNames = []string{skill.Metadata.Name}
		skill.Disclosures = []string{
			"Codex discovers .agents/skills from the working directory through the repository root; other clients can discover the same directory.",
			"Skills inherit session tools, model, permissions and invocation defaults. Codex owns skill selection and content interpretation.",
		}
		skills[id] = skill
	}

	result.Files = append(result.Files, files...)
	result.Skills = skills

	for _, id := range slices.Sorted(maps.Keys(setup.MCP)) {
		server := setup.MCP[id]
		if !mcpNamePattern.MatchString(server.Name) {
			return adapter.Compilation{}, fmt.Errorf("Codex MCP server %q name %q: must match %s", id, server.Name, mcpNamePattern)
		}

		native := make(map[string]any)
		switch server.Transport {
		case "stdio":
			if server.Launcher.Command == "" {
				return adapter.Compilation{}, fmt.Errorf("Codex MCP server %q requires a prepared stdio launcher", id)
			}

			native["command"] = server.Launcher.Command
			native["args"] = append([]string{}, server.Launcher.Arguments...)

			// Codex filters the launcher's environment. Forward every candidate;
			// OpenLune still resolves the ordered alternatives only at launch.
			var environmentSources []string

			for _, references := range server.EnvironmentFrom {
				for _, reference := range references {
					if name, inherited := strings.CutPrefix(reference, "env:"); inherited {
						environmentSources = append(environmentSources, name)
					}
				}
			}

			slices.Sort(environmentSources)
			environmentSources = slices.Compact(environmentSources)

			if len(environmentSources) != 0 {
				native["env_vars"] = environmentSources
			}
		case "http":
			if server.URL == "" {
				return adapter.Compilation{}, fmt.Errorf("Codex MCP server %q requires an HTTP url", id)
			}

			native["url"] = server.URL
		default:
			return adapter.Compilation{}, fmt.Errorf("Codex MCP server %q: unsupported transport %q", id, server.Transport)
		}

		if server.Tools != nil && !slices.Contains(server.Tools, "*") {
			native["enabled_tools"] = slices.Clone(server.Tools)
		}

		content, err := json.Marshal(native)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("Codex MCP server %q: %w", id, err)
		}

		result.Entries = append(result.Entries, artifact.Entry{
			Resource: spec.Resource{
				Kind: spec.MCPKind,
				ID:   id,
			},
			Path:    mcpPath,
			Format:  "toml",
			Object:  "mcp_servers",
			Key:     server.Name,
			Content: content,
		})
		if result.MCP == nil {
			result.MCP = make(map[string]adapter.MCPCompilation)
		}

		result.MCP[id] = adapter.MCPCompilation{
			NativeName: server.Name,
			Tools:      slices.Clone(server.Tools),
			Inherited:  server.Tools == nil,
		}
	}

	if len(result.Entries) != 0 {
		result.Disclosures = append(result.Disclosures, "Codex owns MCP startup, trust, connections, OAuth and server tool availability; server exposure does not grant agent access.")
	}

	return result, nil
}

func nativeSetting(value *string) (adapter.Setting, error) {
	if value == nil {
		return adapter.Setting{Inherited: true}, nil
	}

	if strings.TrimSpace(*value) == "" || !utf8.ValidString(*value) || strings.ContainsRune(*value, 0) {
		return adapter.Setting{}, fmt.Errorf("must contain nonblank UTF-8 text without NUL")
	}

	return adapter.Setting{Value: *value}, nil
}

func (Adapter) AllowsNativePath(name string) bool {
	if name == instructionPath || adapter.AllowsSkillPath(name, skillDirectory) {
		return true
	}

	id, found := strings.CutPrefix(name, agentDirectory)
	id, suffix := strings.CutSuffix(id, ".toml")

	return found && suffix && spec.ValidResourceID(id)
}

func (Adapter) AllowsSkillFile(name, resourceID string) bool {
	return adapter.AllowsSkillPath(name, skillDirectory) && strings.HasPrefix(name, skillDirectory+"/"+resourceID+"/")
}

func (Adapter) AllowsTOMLEntry(path, object, key string) bool {
	// Previously owned keys stay protected even when Codex rejects their names.
	return path == mcpPath && object == "mcp_servers" && spec.ValidateNativeName(key) == nil
}
