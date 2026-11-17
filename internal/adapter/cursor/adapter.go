// Package cursor renders project-local configuration for the Cursor editor.
//
// Subagents inherit parent tools; readonly cannot express a tool allowlist.
// Model selectors can include effort/context bracket parameters:
// https://cursor.com/docs/subagents
// Skills require matching directory/native names and permit nested discovery:
// https://cursor.com/docs/skills
// Desktop MCP configuration has no documented per-server exposure allowlist;
// enablement and approval belong to the client:
// https://cursor.com/docs/mcp
package cursor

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

const skillDirectory = ".cursor/skills"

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
		Disclosures: []string{
			"This setup targets the Cursor desktop editor; CLI and cloud execution are outside this adapter's support claim.",
			"Configuration checks do not establish Cursor discovery or runtime behavior. Workspace trust, permissions, settings and invocation overrides still apply.",
			"Cursor also discovers compatible Claude and Codex agent/skill directories; native Cursor definitions take precedence over matching agent names. Other client configuration can affect discovery.",
		},
	}

	if setup.Instructions != nil {
		result.Files = append(result.Files, artifact.File{
			Resource: spec.Resource{Kind: spec.InstructionsKind},
			Path:     "AGENTS.md",
			Content:  bytes.Clone(setup.Instructions.Source.Content),
		})
	}

	for _, id := range slices.Sorted(maps.Keys(setup.Agents)) {
		agent := setup.Agents[id]
		if err := spec.ValidateNativeName(agent.Name); err != nil {
			return adapter.Compilation{}, fmt.Errorf("cursor agent %q name: %w", id, err)
		}

		if agent.Capabilities != nil || len(agent.NativeTools) != 0 {
			return adapter.Compilation{}, fmt.Errorf("cursor agent %q tools: Cursor editor subagents inherit parent tools; explicit capabilities or nativeTools cannot be represented by its readonly setting. Omit them or choose another client", id)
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
			NativeName:  agent.Name,
			Description: agent.Description,
			Capabilities: adapter.CapabilityMapping{
				Inherited: true,
				Disclosures: []string{
					"Cursor subagents inherit all parent tools, including configured MCP tools. This is not a sandbox or an explicit tool allowlist.",
				},
			},
			NativeTools: slices.Clone(agent.NativeTools),
			Model:       model,
			Effort:      effort,
		}

		if !model.Inherited {
			result.Disclosures = append(result.Disclosures, fmt.Sprintf("Cursor agent %s model parameters remain subject to model availability, plan limits and team restrictions; Cursor can fall back to a compatible model.", id))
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
		skill.Disclosures = []string{
			"Cursor may invoke skills automatically or by /name. Skills add instructions and supporting files, not tool permissions or model settings.",
			"Cursor recursively discovers SKILL.md files, including nested supporting directories. Other skill locations and client settings can shadow or disable skills.",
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
		result.Disclosures = append(result.Disclosures, "Cursor owns MCP discovery, startup, connections, authentication and tool approval. Exposure does not grant agents MCP access; inherited subagent tools can include configured MCP tools.")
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

	base, found := strings.CutPrefix(name, ".cursor/agents/")
	base, suffix := strings.CutSuffix(base, ".md")

	return found && suffix && spec.ValidResourceID(base)
}

func (Adapter) AllowsSkillFile(name, resourceID string) bool {
	return adapter.AllowsSkillPath(name, skillDirectory) && strings.HasPrefix(name, skillDirectory+"/"+resourceID+"/")
}
