// Package geminicli renders Gemini CLI's project-local native configuration.
package geminicli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

const skillDirectory = ".gemini/skills"

var resourceIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
var agentNamePattern = regexp.MustCompile(`^[a-z0-9_-]+$`)

// These tools expose separate file operations; no shell is needed to map them.
var capabilityTools = []adapter.Tool{
	{
		Name:         "read_file",
		Capabilities: []spec.Capability{"files.read"},
	},
	{
		Name:         "list_directory",
		Capabilities: []spec.Capability{"files.find"},
	},
	{
		Name:         "glob",
		Capabilities: []spec.Capability{"files.find"},
	},
	{
		Name:         "grep_search",
		Capabilities: []spec.Capability{"files.search"},
	},
	{
		Name:         "write_file",
		Capabilities: []spec.Capability{"files.write"},
	},
	{
		Name:         "replace",
		Capabilities: []spec.Capability{"files.write"},
	},
}

type Adapter struct{}

var _ adapter.Adapter = Adapter{}

func (Adapter) Definition() adapter.Definition {
	return adapter.Definition{
		Identity: adapter.Identity{
			Client:         client.GeminiCLI,
			AdapterVersion: "1",
		},
		InstructionPaths: []string{"GEMINI.md"},
	}
}

func (a Adapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	result := adapter.Compilation{
		Identity: a.Definition().Identity,
		Agents:   make(map[string]adapter.AgentCompilation),
		Disclosures: []string{
			"Configuration checks do not establish Gemini CLI discovery or runtime behavior. Workspace trust, settings, policies and invocation overrides still apply.",
			"Tool selection does not replace client permissions or sandboxing. Gemini CLI owns model availability and subagent execution.",
		},
	}

	if setup.Instructions != nil {
		result.Files = append(result.Files, artifact.File{
			Resource: spec.Resource{Kind: spec.InstructionsKind},
			Path:     "GEMINI.md",
			Content:  bytes.Clone(setup.Instructions.Source.Content),
		})
	}

	for _, id := range slices.Sorted(maps.Keys(setup.Agents)) {
		agent := setup.Agents[id]
		if !agentNamePattern.MatchString(agent.Name) {
			return adapter.Compilation{}, fmt.Errorf("gemini-cli agent %q name: Gemini CLI requires lowercase letters, numbers, hyphens or underscores", id)
		}

		if agent.Effort != nil {
			return adapter.Compilation{}, fmt.Errorf("gemini-cli agent %q effort: Gemini CLI custom subagent frontmatter has no effort setting", id)
		}

		model := adapter.Setting{Inherited: agent.Model == nil}
		if agent.Model != nil {
			if err := spec.ValidateNativeName(*agent.Model); err != nil {
				return adapter.Compilation{}, fmt.Errorf("gemini-cli agent %q model: %w", id, err)
			}

			model.Value = *agent.Model
		}

		mapping := adapter.CapabilityMapping{
			Requested: slices.Clone(agent.Capabilities),
			Inherited: agent.Capabilities == nil,
		}

		if !mapping.Inherited {
			tools, err := adapter.MapTools(agent.Capabilities, capabilityTools)
			if err != nil {
				return adapter.Compilation{}, fmt.Errorf("gemini-cli agent %q: %w", id, err)
			}

			mapping.Granted = tools
		}

		for _, tool := range agent.NativeTools {
			if strings.HasPrefix(strings.TrimSpace(tool), "mcp_") || tool == "read_mcp_resource" || tool == "list_mcp_resources" {
				return adapter.Compilation{}, fmt.Errorf("gemini-cli agent %q nativeTools: MCP access is outside native-tool additions: %q", id, tool)
			}
		}

		tools, err := adapter.ComposeTools(mapping, agent.NativeTools)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("gemini-cli agent %q: %w", id, err)
		}

		mapping.Disclosures = []string{"Gemini CLI resolves native tool names and availability. Read/search/edit operations can reveal existing content; editing may need separately requested reads."}
		if mapping.Inherited {
			mapping.Disclosures = append(mapping.Disclosures, "Tools inherit parent-session defaults, potentially including shell, editing and MCP access.")
		}

		content := []byte("---\nname: " + jsonValue(agent.Name) + "\ndescription: " + jsonValue(agent.Description) + "\nkind: local\n")
		if !mapping.Inherited {
			content = append(content, []byte("tools: "+jsonValue(tools)+"\n")...)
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
			Path:    ".gemini/agents/" + id + ".md",
			Content: content,
		})
		result.Agents[id] = adapter.AgentCompilation{
			NativeName:   agent.Name,
			Description:  agent.Description,
			Capabilities: mapping,
			NativeTools:  slices.Clone(agent.NativeTools),
			Tools:        tools,
			Model:        model,
			Effort:       adapter.Setting{Inherited: true},
		}
	}

	files, skills, err := adapter.CompileSkills(setup.Skills, skillDirectory)
	if err != nil {
		return adapter.Compilation{}, fmt.Errorf("gemini-cli: %w", err)
	}

	invocations := make(map[string]string)
	for _, id := range slices.Sorted(maps.Keys(skills)) {
		skill := skills[id]
		nativeName := strings.Map(func(character rune) rune {
			if strings.ContainsRune(":\\/<>*?\"|", character) {
				return '-'
			}

			return character
		}, skill.Metadata.Name)
		invocation := strings.ToLower(nativeName)
		if previous, found := invocations[invocation]; found {
			return adapter.Compilation{}, fmt.Errorf("gemini-cli skill %q: native invocation %q conflicts with skill %q after Gemini CLI name sanitization and case-insensitive lookup", id, nativeName, previous)
		}

		invocations[invocation] = id
		skill.InvocationNames = []string{nativeName}
		skill.Disclosures = []string{
			"Gemini CLI owns skill activation and permissions. Skills add instructions and supporting files, not tools or model settings.",
			"Workspace .agents/skills aliases take precedence over .gemini/skills; client settings and other skill locations can shadow or disable skills. Gemini CLI sanitizes native names for invocation.",
		}
		skills[id] = skill
	}

	result.Files = append(result.Files, files...)
	result.Skills = skills
	entries, mcp, err := compileMCP(setup.MCP)
	if err != nil {
		return adapter.Compilation{}, err
	}

	result.Entries = entries
	result.MCP = mcp
	if len(entries) != 0 {
		result.Disclosures = append(result.Disclosures,
			"Gemini CLI owns MCP discovery, startup, connections and authentication. Exposure does not grant agents MCP access.",
			"Gemini CLI sanitizes sensitive inherited environment variables before stdio launch; env: sources can only resolve values the client passes to the launcher. Named OS credentials remain resolved by OpenLune at launch.",
		)
	}

	return result, nil
}

func jsonValue(value any) string {
	encoded, _ := json.Marshal(value)

	return string(encoded)
}

func (Adapter) AllowsNativePath(name string) bool {
	if name == "GEMINI.md" || adapter.AllowsSkillPath(name, skillDirectory) {
		return true
	}

	base, found := strings.CutPrefix(name, ".gemini/agents/")
	base, suffix := strings.CutSuffix(base, ".md")

	return found && suffix && len(base) <= 64 && resourceIDPattern.MatchString(base)
}

func (Adapter) AllowsSkillFile(name, resourceID string) bool {
	return adapter.AllowsSkillPath(name, skillDirectory) && strings.HasPrefix(name, skillDirectory+"/"+resourceID+"/")
}
