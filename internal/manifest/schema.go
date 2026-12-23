package manifest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/spec"

	"go.yaml.in/yaml/v3"
)

// YAML declarations are separate from the loaded, client-independent spec.
// The decoder owns YAML syntax; validation below enforces product semantics.
type declaration struct {
	Version      string                            `yaml:"version"`
	Instructions map[string]instructionDeclaration `yaml:"instructions"`
	Agents       map[string]agentDeclaration       `yaml:"agents"`
	Skills       map[string]skillDeclaration       `yaml:"skills"`
	MCP          map[string]mcpDeclaration         `yaml:"mcp"`
	Commit       []client.ID                       `yaml:"commit"`
}

type skillDeclaration struct {
	Source string `yaml:"source"`
}

type mcpDeclaration struct {
	Name            *string                            `yaml:"name"`
	Transport       string                             `yaml:"transport"`
	URL             string                             `yaml:"url"`
	Headers         map[string]string                  `yaml:"headers"`
	HeadersFrom     map[string]string                  `yaml:"headersFrom"`
	Command         string                             `yaml:"command"`
	Arguments       []string                           `yaml:"args"`
	Environment     map[string]string                  `yaml:"env"`
	EnvironmentFrom map[string]spec.EnvironmentSources `yaml:"envFrom"`
	Initialize      *initialization.Declaration        `yaml:"initialize"`
	Install         *spec.MCPInstallation              `yaml:"install"`
	Tools           []string                           `yaml:"tools"`
}

type instructionDeclaration struct {
	Source string   `yaml:"source"`
	Paths  []string `yaml:"paths"`
}

type agentDeclaration struct {
	Name         *string                     `yaml:"name"`
	Description  string                      `yaml:"description"`
	Instructions string                      `yaml:"instructions"`
	Capabilities []spec.Capability           `yaml:"capabilities"`
	Skills       []string                    `yaml:"skills"`
	MCP          []string                    `yaml:"mcp"`
	Effort       *string                     `yaml:"effort"`
	Clients      map[client.ID]agentSettings `yaml:"clients"`
}

var unknownFieldType = regexp.MustCompile(`^(line \d+: field .+ not found) in type \S+$`)

func decode(content []byte, manifestPath string) (Manifest, error) {
	reader := yaml.NewDecoder(bytes.NewReader(content))
	reader.KnownFields(true)
	var declared declaration

	if err := reader.Decode(&declared); err != nil {
		if singleInstructionSource(content) {
			return Manifest{}, fmt.Errorf("instructions.source: instructions is a map of named entries; declare the file as instructions.<id>.source, for example instructions.project.source")
		}

		// The decoder reports each mismatch on its own line and names the Go
		// type an unknown field was looked up in.
		var mismatches *yaml.TypeError
		if errors.As(err, &mismatches) {
			problems := make([]string, len(mismatches.Errors))

			for index, problem := range mismatches.Errors {
				problems[index] = unknownFieldType.ReplaceAllString(problem, "$1")
			}

			return Manifest{}, fmt.Errorf("decode YAML: %s", strings.Join(problems, "; "))
		}

		return Manifest{}, fmt.Errorf("decode YAML: %w", err)
	}

	if err := reader.Decode(new(any)); !errors.Is(err, io.EOF) {
		if err != nil {
			return Manifest{}, fmt.Errorf("trailing YAML: %w", err)
		}

		return Manifest{}, fmt.Errorf("expected exactly one YAML document")
	}

	if declared.Version != "0.1" {
		return Manifest{}, fmt.Errorf("unsupported format version %q; expected \"0.1\"", declared.Version)
	}

	document := Manifest{
		Path: manifestPath,
		setup: spec.Setup{
			Instructions: make(map[string]spec.Instructions, len(declared.Instructions)),
			Agents:       make(map[string]spec.Agent, len(declared.Agents)),
			Skills:       make(map[string]spec.Skill, len(declared.Skills)),
			MCP:          make(map[string]spec.MCPServer, len(declared.MCP)),
		},
		clients: make(map[string]map[client.ID]agentSettings, len(declared.Agents)),
		commit:  declared.Commit,
	}

	// Omitted commits nothing; an empty list would read the same way, so it
	// is rejected rather than guessed.
	if declared.Commit != nil && len(declared.Commit) == 0 {
		return Manifest{}, fmt.Errorf("commit: expected at least one client; omit commit to keep generated files local")
	}

	for index, id := range declared.Commit {
		if !id.Valid() {
			return Manifest{}, fmt.Errorf("commit[%d]: unknown client %q; use copilot, claude-code, codex, antigravity or grok-build", index, id)
		}

		if slices.Contains(declared.Commit[:index], id) {
			return Manifest{}, fmt.Errorf("commit[%d]: duplicate client %q", index, id)
		}
	}

	// Every client has a single project-wide instruction file.
	var repositoryWide string

	for _, id := range slices.Sorted(maps.Keys(declared.Instructions)) {
		declaredInstructions := declared.Instructions[id]
		field := "instructions." + id

		if !spec.ValidResourceID(id) {
			return Manifest{}, fmt.Errorf("%s: invalid resource ID; expected a lowercase portable path component without reserved names, characters or trailing dots/spaces", field)
		}

		source, err := sourcePath(declaredInstructions.Source, field+".source")
		if err != nil {
			return Manifest{}, err
		}

		switch {
		case declaredInstructions.Paths == nil && repositoryWide != "":
			return Manifest{}, fmt.Errorf("%s: instructions.%s already applies to the whole repository; give this entry paths", field, repositoryWide)
		case declaredInstructions.Paths == nil:
			repositoryWide = id
		case len(declaredInstructions.Paths) == 0:
			return Manifest{}, fmt.Errorf("%s.paths: expected at least one pattern; omit paths for instructions that apply to the whole repository", field)
		}

		for index, pattern := range declaredInstructions.Paths {
			if err := nonblank(pattern, fmt.Sprintf("%s.paths[%d]", field, index)); err != nil {
				return Manifest{}, err
			}
		}

		document.setup.Instructions[id] = spec.Instructions{
			Source: source,
			Paths:  declaredInstructions.Paths,
		}
	}

	names := make(map[string]string)

	for id, declaredAgent := range declared.Agents {
		field := "agents." + id

		if !spec.ValidResourceID(id) {
			return Manifest{}, fmt.Errorf("%s: invalid resource ID; expected a lowercase portable path component without reserved names, characters or trailing dots/spaces", field)
		}

		name := id

		if declaredAgent.Name != nil {
			name = *declaredAgent.Name
		}

		if err := spec.ValidateNativeName(name); err != nil {
			return Manifest{}, fmt.Errorf("%s.name: %w", field, err)
		}

		if previous, exists := names[name]; exists {
			return Manifest{}, fmt.Errorf("%s.name: duplicate native name %q, also used by agents.%s", field, name, previous)
		}

		if err := nonblank(declaredAgent.Description, field+".description"); err != nil {
			return Manifest{}, err
		}

		source, err := sourcePath(declaredAgent.Instructions, field+".instructions")
		if err != nil {
			return Manifest{}, err
		}

		if err := validateCapabilities(declaredAgent.Capabilities, field+".capabilities"); err != nil {
			return Manifest{}, err
		}

		for index, skill := range declaredAgent.Skills {
			if _, declared := declared.Skills[skill]; !declared {
				return Manifest{}, fmt.Errorf("%s.skills[%d]: unknown skill %q; expected the ID of a declared skill", field, index, skill)
			}

			if slices.Contains(declaredAgent.Skills[:index], skill) {
				return Manifest{}, fmt.Errorf("%s.skills[%d]: duplicate skill %q", field, index, skill)
			}
		}

		for index, server := range declaredAgent.MCP {
			if _, declared := declared.MCP[server]; !declared {
				return Manifest{}, fmt.Errorf("%s.mcp[%d]: unknown MCP server %q; expected the ID of a declared server", field, index, server)
			}

			if slices.Contains(declaredAgent.MCP[:index], server) {
				return Manifest{}, fmt.Errorf("%s.mcp[%d]: duplicate MCP server %q", field, index, server)
			}
		}

		if declaredAgent.Effort != nil {
			switch *declaredAgent.Effort {
			case "low", "medium", "high":
			default:
				return Manifest{}, fmt.Errorf("%s.effort: expected low, medium, or high; use %s.clients.<client>.effort for client-specific levels", field, field)
			}
		}

		for clientID, settings := range declaredAgent.Clients {
			clientField := field + ".clients." + string(clientID)

			if !clientID.Valid() {
				return Manifest{}, fmt.Errorf("%s: unknown client", clientField)
			}

			if err := validateCapabilities(settings.Capabilities, clientField+".capabilities"); err != nil {
				return Manifest{}, err
			}

			for index, name := range settings.NativeTools {
				if err := spec.ValidateNativeName(name); err != nil {
					return Manifest{}, fmt.Errorf("%s.nativeTools[%d]: %w", clientField, index, err)
				}
			}

			for setting, value := range map[string]*string{"model": settings.Model, "effort": settings.Effort} {
				if value != nil {
					if err := nonblank(*value, clientField+"."+setting); err != nil {
						return Manifest{}, err
					}
				}
			}
		}

		names[name] = id
		document.setup.Agents[id] = spec.Agent{
			Name:            name,
			Description:     declaredAgent.Description,
			Instructions:    source,
			Capabilities:    declaredAgent.Capabilities,
			Skills:          declaredAgent.Skills,
			MCP:             declaredAgent.MCP,
			Effort:          declaredAgent.Effort,
			EffortIsDefault: declaredAgent.Effort != nil,
		}
		document.clients[id] = declaredAgent.Clients
	}

	names = make(map[string]string)

	for id, declaredServer := range declared.MCP {
		field := "mcp." + id
		name := id

		if declaredServer.Name != nil {
			name = *declaredServer.Name
		}

		if !spec.ValidResourceID(id) {
			return Manifest{}, fmt.Errorf("%s: invalid resource ID; expected a lowercase portable path component without reserved names, characters or trailing dots/spaces", field)
		}

		if err := spec.ValidateNativeName(name); err != nil {
			return Manifest{}, fmt.Errorf("%s.name: %w", field, err)
		}

		if previous, found := names[name]; found {
			return Manifest{}, fmt.Errorf("%s.name: duplicate native name %q, also used by mcp.%s", field, name, previous)
		}

		for index, tool := range declaredServer.Tools {
			if err := spec.ValidateNativeName(tool); err != nil {
				return Manifest{}, fmt.Errorf("%s.tools[%d]: %w", field, index, err)
			}
		}

		server := spec.MCPServer{
			Name:            name,
			Transport:       declaredServer.Transport,
			URL:             declaredServer.URL,
			Headers:         declaredServer.Headers,
			Command:         declaredServer.Command,
			Arguments:       declaredServer.Arguments,
			Environment:     declaredServer.Environment,
			EnvironmentFrom: declaredServer.EnvironmentFrom,
			Install:         declaredServer.Install,
			Initialize:      declaredServer.Initialize,
			Tools:           declaredServer.Tools,
		}

		if declaredServer.HeadersFrom != nil {
			server.HeadersFrom = make(map[string]spec.HeaderTemplate, len(declaredServer.HeadersFrom))
		}

		for header, value := range declaredServer.HeadersFrom {
			template, err := spec.ParseHeaderTemplate(value)
			if err != nil {
				return Manifest{}, fmt.Errorf("%s.headersFrom.%s: %w", field, header, err)
			}

			server.HeadersFrom[header] = template
		}

		if err := mcp.Validate(server); err != nil {
			return Manifest{}, fmt.Errorf("%s: %w", field, err)
		}

		names[name] = id
		document.setup.MCP[id] = server
	}

	for id, declaredSkill := range declared.Skills {
		field := "skills." + id

		if !spec.ValidResourceID(id) {
			return Manifest{}, fmt.Errorf("%s: invalid resource ID; expected a lowercase portable path component without reserved names, characters or trailing dots/spaces", field)
		}

		if err := nonblank(declaredSkill.Source, field+".source"); err != nil {
			return Manifest{}, err
		}

		source, err := normalizeRelativePath(declaredSkill.Source)
		if err != nil {
			return Manifest{}, fmt.Errorf("%s.source: %w", field, err)
		}

		document.setup.Skills[id] = spec.Skill{Source: spec.SkillSource{Path: source}}
	}

	return document, nil
}

// singleInstructionSource reports whether a manifest the schema rejected uses
// the earlier instructions.source form, so the error can name the new one.
func singleInstructionSource(content []byte) bool {
	var document struct {
		Instructions map[string]yaml.Node `yaml:"instructions"`
	}

	if err := yaml.Unmarshal(content, &document); err != nil {
		return false
	}

	source, found := document.Instructions["source"]

	return found && source.Kind == yaml.ScalarNode
}

func nonblank(value, field string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s: expected a nonblank string", field)
	}

	return nil
}

func sourcePath(value, field string) (spec.Source, error) {
	if err := nonblank(value, field); err != nil {
		return spec.Source{}, err
	}

	cleaned, err := NormalizePath(value)
	if err != nil {
		return spec.Source{}, fmt.Errorf("%s: %w", field, err)
	}

	return spec.Source{Path: cleaned}, nil
}

func validateCapabilities(capabilities []spec.Capability, field string) error {
	for index, capability := range capabilities {
		switch capability {
		case "files.read", "files.find", "files.search", "files.write", "web.fetch", "web.search", "shell.exec", "agents.delegate":
		default:
			return fmt.Errorf("%s[%d]: unknown or unsupported capability %q", field, index, capability)
		}

		if slices.Contains(capabilities[:index], capability) {
			return fmt.Errorf("%s[%d]: duplicate capability %q", field, index, capability)
		}
	}

	return nil
}
