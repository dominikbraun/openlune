// Package antigravity renders project configuration for Antigravity CLI and App.
//
// CLI/App share discovery locations and precedence:
// https://antigravity.google/docs/customization-discovery/
// Markdown profiles use native model tiers and explicit tools, with mandatory
// collaboration control and optional exclusion of default components:
// https://antigravity.google/docs/subagents/
// https://antigravity.google/docs/build-plugins/#subagents
// https://antigravity.google/docs/hooks/#supported-tools
// Retired default file tools remain documented for explicit custom-agent lists:
// https://antigravity.google/docs/changelog/
// MCP HTTP uses serverUrl, not httpUrl; empty enabledTools exposes all tools:
// https://antigravity.google/docs/mcp/
// Skills use the shared .agents/skills location:
// https://antigravity.google/docs/skills/
package antigravity

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

const skillDirectory = ".agents/skills"

// Native selectors keep portable capabilities separate; shell and delegation
// retain their broader execution semantics through disclosures.
var capabilityTools = []adapter.Tool{
	{
		Name:         "view_file",
		Capabilities: []spec.Capability{"files.read"},
	},
	{
		Name:         "list_dir",
		Capabilities: []spec.Capability{"files.find"},
	},
	{
		Name:         "find_by_name",
		Capabilities: []spec.Capability{"files.find"},
	},
	{
		Name:         "grep_search",
		Capabilities: []spec.Capability{"files.search"},
	},
	{
		Name:         "write_to_file",
		Capabilities: []spec.Capability{"files.write"},
	},
	{
		Name:         "replace_file_content",
		Capabilities: []spec.Capability{"files.write"},
	},
	{
		Name:         "multi_replace_file_content",
		Capabilities: []spec.Capability{"files.write"},
	},
	{
		Name:         "read_url_content",
		Capabilities: []spec.Capability{"web.fetch"},
	},
	{
		Name:         "search_web",
		Capabilities: []spec.Capability{"web.search"},
	},
	{
		Name:         "run_command",
		Capabilities: []spec.Capability{"shell.exec"},
	},
	{
		Name:         "invoke_subagent",
		Capabilities: []spec.Capability{"agents.delegate"},
	},
	{
		Name:         "manage_subagents",
		Capabilities: []spec.Capability{"agents.delegate"},
	},
}

type Adapter struct{}

var _ adapter.Adapter = Adapter{}

func (Adapter) Definition() adapter.Definition {
	return adapter.Definition{
		Client:           client.Antigravity,
		InstructionPaths: []string{"AGENTS.md", "GEMINI.md", ".agents/AGENTS.md", ".agents/GEMINI.md"},
	}
}

func (a Adapter) Compile(setup spec.Setup) (adapter.Compilation, error) {
	result := adapter.Compilation{
		Client: a.Definition().Client,
		Agents: make(map[string]adapter.AgentCompilation),
		Disclosures: []string{
			"Configuration checks do not establish Antigravity CLI or App discovery or runtime behavior. Workspace trust, settings, policies and invocation overrides still apply.",
			"Tool selection does not replace client permissions or sandboxing. Antigravity owns model availability and subagent execution.",
			"Antigravity loads both AGENTS.md and GEMINI.md and workspace customization aliases. Other rules, discovery manifests and personal configuration can change the loaded setup.",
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
			return adapter.Compilation{}, fmt.Errorf("antigravity agent %q name: %w", id, err)
		}

		if agent.Effort != nil {
			result.Deviate(spec.AgentKind, id, "Antigravity custom agents have no effort setting; the declared effort is not applied.")
		}

		model := adapter.Setting{Inherited: agent.Model == nil}
		if agent.Model != nil {
			if err := spec.ValidateNativeName(*agent.Model); err != nil {
				return adapter.Compilation{}, fmt.Errorf("antigravity agent %q model: %w", id, err)
			}

			// The Markdown loader accepts model tiers, not the SDK's arbitrary
			// model names. Validate as the native parser does; keep authored text.
			switch strings.ToLower(strings.TrimSpace(*agent.Model)) {
			case "inherit", "flash_lite", "flash", "pro":
			default:
				return adapter.Compilation{}, fmt.Errorf("antigravity agent %q model: unknown model tier %q; expected inherit, flash_lite, flash or pro", id, *agent.Model)
			}

			model.Value = *agent.Model
		}

		mapping := adapter.CapabilityMapping{
			Requested: slices.Clone(agent.Capabilities),
			Inherited: agent.Capabilities == nil,
		}

		if !mapping.Inherited {
			tools, broadened, err := adapter.MapTools(agent.Capabilities, capabilityTools)
			if err != nil {
				return adapter.Compilation{}, fmt.Errorf("antigravity agent %q: %w", id, err)
			}

			mapping.Granted = tools
			result.Deviate(spec.AgentKind, id, broadened...)
		}

		for _, tool := range agent.NativeTools {
			if strings.HasPrefix(strings.TrimSpace(tool), "mcp_") || tool == "call_mcp_tool" || tool == "read_resource" || tool == "list_resources" {
				return adapter.Compilation{}, fmt.Errorf("antigravity agent %q nativeTools: MCP access is outside native-tool additions: %q", id, tool)
			}
		}

		tools, err := adapter.ComposeTools(mapping, agent.NativeTools)
		if err != nil {
			return adapter.Compilation{}, fmt.Errorf("antigravity agent %q: %w", id, err)
		}

		mapping.Disclosures = []string{
			"Antigravity resolves native tool names and availability. Read/search/edit operations can reveal existing content; editing may need separately requested reads.",
			"Antigravity always includes its send_message collaboration tool, even with an explicit built-in tool selection.",
		}
		if mapping.Inherited {
			mapping.Disclosures = append(mapping.Disclosures, "Omitted tools retain Antigravity defaults, potentially including shell, editing and MCP access.")
		} else {
			mapping.Disclosures = append(mapping.Disclosures, "Explicit tools exclude default prompt components and built-in tools, and disable workspace MCP inheritance. Native hooks and permissions still apply.")
		}

		if slices.Contains(agent.Capabilities, "web.fetch") {
			mapping.Disclosures = append(mapping.Disclosures, "Antigravity may not expose read_url_content to custom agents; see OpenLune's agent compatibility guide.")
		}

		if slices.Contains(agent.Capabilities, "shell.exec") {
			mapping.Disclosures = append(mapping.Disclosures, "Shell execution can read or write files and access the network beyond named portable capabilities, subject to Antigravity permissions and sandbox settings. The shell.exec mapping does not request manage_task; Antigravity may still provide it to custom agents.")
		}

		if slices.Contains(agent.Capabilities, "agents.delegate") {
			mapping.Disclosures = append(mapping.Disclosures, "Delegated agents use their selected profile's tools, not the caller's portable tool selection; Antigravity inherits parent safety permissions and sandbox settings. Native nesting is limited to 10 levels, with inherit, branch or share workspace options; parent agents retain access to child workspaces.")
		}

		if len(agent.NativeTools) != 0 {
			mapping.Disclosures = append(mapping.Disclosures, "Native tool requests can add access beyond portable capabilities. Antigravity documents that unknown or misspelled tools can prevent subagent execution.")
		}

		content := []byte("---\nname: " + jsonValue(agent.Name) + "\ndescription: " + jsonValue(agent.Description) + "\nsubagent: true\n")
		if !mapping.Inherited {
			content = append(content, []byte("tools: "+jsonValue(tools)+"\nexcludeDefaultComponents: true\ninheritMcp: false\n")...)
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
			Path:    ".agents/agents/" + id + ".md",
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
		return adapter.Compilation{}, fmt.Errorf("antigravity: %w", err)
	}

	for id, skill := range skills {
		skill.InvocationNames = []string{skill.Metadata.Name}
		skill.Disclosures = []string{
			"Antigravity owns skill activation and permissions. Skills add instructions and supporting files, not tools or model settings.",
			"CLI and App share .agents/skills discovery. Other clients can discover the same directory; discovery manifests, customization aliases and personal skills can shadow or disable skills.",
		}
		skills[id] = skill
	}

	result.Files = append(result.Files, files...)
	result.Skills = skills
	if err := compileMCP(setup.MCP, &result); err != nil {
		return adapter.Compilation{}, err
	}

	if len(result.Entries) != 0 {
		result.Disclosures = append(result.Disclosures,
			"Antigravity owns MCP discovery, startup, connections and authentication. Exposure does not grant agents MCP access.",
			"Stdio env: sources can only resolve values the launching surface passes to OpenLune. Named OS credentials remain resolved by OpenLune at launch.",
		)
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

	base, found := strings.CutPrefix(name, ".agents/agents/")
	base, suffix := strings.CutSuffix(base, ".md")

	return found && suffix && spec.ValidResourceID(base)
}

func (Adapter) AllowsSkillFile(name, resourceID string) bool {
	return adapter.AllowsSkillPath(name, skillDirectory) && strings.HasPrefix(name, skillDirectory+"/"+resourceID+"/")
}
