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
	}

	// Nested AGENTS.md files scope by directory only and match no globs.
	adapter.CompileInstructions(setup.Instructions, instructionPath, func(string, spec.Instructions) (artifact.File, string) {
		return artifact.File{}, "Codex cannot scope instructions to path patterns; these instructions are not applied."
	}, &result)

	for _, id := range slices.Sorted(maps.Keys(setup.Agents)) {
		agent := setup.Agents[id]
		if err := spec.ValidateNativeName(agent.Name); err != nil {
			return adapter.Compilation{}, fmt.Errorf("Codex agent %q name: %w", id, err)
		}

		if agent.Capabilities != nil || len(agent.NativeTools) != 0 {
			result.Deviate(spec.AgentKind, id, "Codex cannot restrict this agent's tools; the agent inherits every tool of the parent session.")
		}

		// Skills are inherited too, so only an empty selection goes unexpressed.
		if agent.Skills != nil && len(agent.Skills) == 0 {
			result.Deviate(spec.AgentKind, id, "Codex cannot withhold skills from this agent; the agent inherits the skills of the parent session.")
		}

		// MCP servers are inherited too; a selection that leaves out a declared
		// server or requests none goes unexpressed.
		result.Deviate(spec.AgentKind, id, adapter.InheritedMCPDeviation(agent)...)

		if agent.MCP != nil && len(agent.MCP) == 0 {
			result.Deviate(spec.AgentKind, id, "Codex cannot withhold MCP servers from this agent; the agent inherits the MCP servers of the parent session.")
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
			NativeName:   agent.Name,
			Description:  agent.Description,
			Capabilities: adapter.CapabilityMapping{Inherited: true},
			Skills:       slices.Clone(agent.Skills),
			MCP:          slices.Clone(agent.MCP),
			Model:        model,
			Effort:       effort,
		}
	}

	files, skills, err := adapter.CompileSkills(setup.Skills, skillDirectory)
	if err != nil {
		return adapter.Compilation{}, fmt.Errorf("Codex: %w", err)
	}

	for id, skill := range skills {
		skill.InvocationNames = []string{skill.Metadata.Name}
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

		var rendered map[string]spec.HeaderTemplate
		var disclosures []string

		switch server.Transport {
		case "stdio":
			if server.Launcher == nil {
				disclosures = plainStdio(id, server, native, &result)

				break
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

			if len(server.Headers) != 0 {
				native["http_headers"] = server.Headers
			}

			rendered = httpHeaderSources(server.HeadersFrom, native)

			for _, header := range slices.Sorted(maps.Keys(server.HeadersFrom)) {
				if _, expressed := rendered[header]; !expressed {
					result.Deviate(spec.MCPKind, id, fmt.Sprintf("Codex can only send an environment variable as a whole header value or as an Authorization bearer token; the %s header is omitted and the server will likely refuse requests. To keep it, put the full value in one variable and declare the header as ${env:NAME}.", header))
				}
			}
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
			NativeName:  server.Name,
			Tools:       slices.Clone(server.Tools),
			Inherited:   server.Tools == nil,
			Disclosures: append(adapter.HeaderEnvironmentDisclosures("Codex", rendered), disclosures...),
		}
	}

	return result, nil
}

// plainStdio writes a plain stdio entry into native and returns its
// disclosures. Codex passes entry text literally and has no reference syntax:
// env_vars forwards a variable under its own name. A target is forwarded when
// its own name is one of its env: sources or it has none; otherwise it is
// omitted.
func plainStdio(id string, server spec.MCPServer, native map[string]any, result *adapter.Compilation) []string {
	native["command"] = server.Command
	native["args"] = append([]string{}, server.Arguments...)

	if len(server.Environment) != 0 {
		native["env"] = maps.Clone(server.Environment)
	}

	var forwarded []string

	for _, target := range slices.Sorted(maps.Keys(server.EnvironmentFrom)) {
		sources := server.EnvironmentFrom[target]
		variable := adapter.PlainVariable(target, sources)
		if variable == target || slices.Contains(sources, "env:"+target) {
			forwarded = append(forwarded, target)

			continue
		}

		result.Deviate(spec.MCPKind, id, fmt.Sprintf("Codex can pass a variable to the server only under its own name; %s, which reads %s, is omitted and the server starts without it. To keep it, read the target from the variable of its own name (%s: env:%s).", target, variable, target, target))
	}

	if forwarded != nil {
		native["env_vars"] = forwarded
	}

	return adapter.PlainEnvironmentDisclosures("Codex", forwarded)
}

// httpHeaderSources writes the templates Codex can express into native and
// returns them. Codex does not interpolate header strings: env_http_headers
// sends a variable as the whole value and bearer_token_env_var sends it as the
// Authorization bearer token.
func httpHeaderSources(templates map[string]spec.HeaderTemplate, native map[string]any) map[string]spec.HeaderTemplate {
	rendered := make(map[string]spec.HeaderTemplate)
	whole := make(map[string]string)

	for header, template := range templates {
		switch {
		case len(template) == 1 && template[0].Variable != "":
			whole[header] = template[0].Variable
		case strings.EqualFold(header, "Authorization") && len(template) == 2 && template[0].Literal == "Bearer " && template[1].Variable != "":
			native["bearer_token_env_var"] = template[1].Variable
		default:
			continue
		}

		rendered[header] = template
	}

	if len(whole) != 0 {
		native["env_http_headers"] = whole
	}

	return rendered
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
