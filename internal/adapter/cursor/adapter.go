// Package cursor renders project-local configuration for the Cursor editor.
//
// Subagents inherit parent tools; readonly cannot express a tool allowlist.
// Model selectors can include effort/context bracket parameters:
// https://cursor.com/docs/subagents
// Skills require matching directory/native names and permit nested discovery:
// https://cursor.com/docs/skills
// Rules applied to specific files are .mdc files with comma-separated globs and
// alwaysApply false:
// https://cursor.com/docs/rules
// Desktop MCP configuration has no documented per-server exposure allowlist;
// enablement and approval belong to the client:
// https://cursor.com/docs/mcp
package cursor

import (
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

const (
	ruleDirectory  = ".cursor/rules/"
	ruleSuffix     = ".mdc"
	skillDirectory = ".cursor/skills"
)

var skillNamePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type Adapter struct{}

var _ adapter.Adapter = Adapter{}

func (Adapter) Definition() adapter.Definition {
	return adapter.Definition{
		Client:           client.Cursor,
		InstructionPaths: []string{"AGENTS.md"},
	}
}

func (a Adapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	result := adapter.Compilation{
		Client: a.Definition().Client,
		Agents: make(map[string]adapter.AgentCompilation),
	}

	adapter.CompileInstructions(setup.Instructions, "AGENTS.md", func(id string, instructions spec.Instructions) (artifact.File, string) {
		globs, expressible := adapter.CommaSeparatedPaths(instructions.Paths)
		if !expressible {
			return artifact.File{}, "Cursor splits globs at commas and cannot express a pattern that contains one; these instructions are not applied."
		}

		// Cursor writes globs unquoted and may keep quotes as part of the
		// pattern, so the value has to fit on its line as written.
		if strings.ContainsAny(globs, "\r\n") {
			return artifact.File{}, "Cursor reads globs from a single line and cannot express a pattern that contains a line break; these instructions are not applied."
		}

		return artifact.File{
			Path:    ruleDirectory + id + ruleSuffix,
			Content: append([]byte("---\nglobs: "+globs+"\nalwaysApply: false\n---\n\n"), instructions.Source.Content...),
		}, ""
	}, &result)

	for _, id := range slices.Sorted(maps.Keys(setup.Agents)) {
		agent := setup.Agents[id]
		if err := spec.ValidateNativeName(agent.Name); err != nil {
			return adapter.Compilation{}, fmt.Errorf("cursor agent %q name: %w", id, err)
		}

		if agent.Capabilities != nil || len(agent.NativeTools) != 0 {
			result.Deviate(spec.AgentKind, id, "Cursor cannot restrict this agent's tools; the agent inherits every tool of the parent session.")
		}

		// Skills are inherited too, so only an empty selection goes unexpressed.
		if agent.Skills != nil && len(agent.Skills) == 0 {
			result.Deviate(spec.AgentKind, id, "Cursor cannot withhold skills from this agent; the agent inherits the skills of the parent session.")
		}

		// MCP servers are inherited too; a selection that leaves out a declared
		// server or requests none goes unexpressed.
		result.Deviate(spec.AgentKind, id, adapter.InheritedMCPDeviation(agent)...)

		if agent.MCP != nil && len(agent.MCP) == 0 {
			result.Deviate(spec.AgentKind, id, "Cursor cannot withhold MCP servers from this agent; the agent inherits the MCP servers of the parent session.")
		}

		model, effort, nativeModel, err := modelSettings(agent.Model, agent.Effort)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("cursor agent %q: %w", id, err)
		}

		content := []byte("---\nname: " + jsonValue(agent.Name) + "\ndescription: " + jsonValue(agent.Description) + "\n")
		if !model.Inherited {
			content = append(content, []byte("model: "+jsonValue(nativeModel)+"\n")...)
		}

		content = append(content, []byte("---\n\n")...)
		content = append(content, agent.Instructions.Content...)
		result.Files = append(result.Files, artifact.File{
			Resource: spec.Resource{
				Kind: spec.AgentKind,
				ID:   id,
			},
			Path:    ".cursor/agents/" + id + ".md",
			Content: content,
		})
		result.Agents[id] = adapter.AgentCompilation{
			NativeName:   agent.Name,
			Description:  agent.Description,
			Capabilities: adapter.CapabilityMapping{Inherited: true},
			Skills:       slices.Clone(agent.Skills),
			MCP:          slices.Clone(agent.MCP),
			Model:        model,
			Effort:       effort,
		}
	}

	for _, id := range slices.Sorted(maps.Keys(setup.Skills)) {
		if len(id) > 64 || !skillNamePattern.MatchString(id) {
			return adapter.Compilation{}, fmt.Errorf("Cursor skill %q: Agent Skills names require 1–64 lowercase letters, digits and single hyphens between words", id)
		}

		if setup.Skills[id].Metadata.Name != id {
			return adapter.Compilation{}, fmt.Errorf("cursor skill %q name: Cursor requires the native name %q to match its directory resource ID", id, setup.Skills[id].Metadata.Name)
		}
	}

	files, skills, err := adapter.CompileSkills(setup.Skills, skillDirectory)
	if err != nil {
		return adapter.Compilation{}, fmt.Errorf("cursor: %w", err)
	}

	for id, skill := range skills {
		skill.InvocationNames = []string{skill.Metadata.Name}
		skills[id] = skill
	}

	result.Files = append(result.Files, files...)
	result.Skills = skills
	if err := compileMCP(setup.MCP, &result); err != nil {
		return adapter.Compilation{}, err
	}

	return result, nil
}

func jsonValue(value any) string {
	encoded, _ := json.Marshal(value)

	return string(encoded)
}

func (Adapter) AllowsNativePath(name string) bool {
	if name == "AGENTS.md" || adapter.AllowsSkillPath(name, skillDirectory) {
		return true
	}

	if base, found := strings.CutPrefix(name, ruleDirectory); found {
		base, suffix := strings.CutSuffix(base, ruleSuffix)

		return suffix && spec.ValidResourceID(base)
	}

	base, found := strings.CutPrefix(name, ".cursor/agents/")
	base, suffix := strings.CutSuffix(base, ".md")

	return found && suffix && spec.ValidResourceID(base)
}

func (Adapter) AllowsSkillFile(name, resourceID string) bool {
	return adapter.AllowsSkillPath(name, skillDirectory) && strings.HasPrefix(name, skillDirectory+"/"+resourceID+"/")
}
