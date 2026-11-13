package manifest

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/spec"
)

// YAML declarations are separate from the loaded, client-independent spec.
// The decoder owns YAML syntax; validation below enforces product semantics.
type declaration struct {
	Version      string                      `yaml:"version"`
	Instructions *instructionDeclaration     `yaml:"instructions"`
	Agents       map[string]agentDeclaration `yaml:"agents"`
	Skills       map[string]skillDeclaration `yaml:"skills"`
	MCP          map[string]mcpDeclaration   `yaml:"mcp"`
}

type skillDeclaration struct {
	Source string `yaml:"source"`
}

type mcpDeclaration struct {
	Name        *string                     `yaml:"name"`
	Transport   string                      `yaml:"transport"`
	Command     string                      `yaml:"command"`
	Arguments   []string                    `yaml:"args"`
	Environment map[string]string           `yaml:"env"`
	Initialize  *initialization.Declaration `yaml:"initialize"`
	Install     *spec.MCPInstallation       `yaml:"install"`
	Tools       []string                    `yaml:"tools"`
}

type instructionDeclaration struct {
	Source string `yaml:"source"`
}

type agentDeclaration struct {
	Name         *string                     `yaml:"name"`
	Description  string                      `yaml:"description"`
	Instructions string                      `yaml:"instructions"`
	Capabilities []spec.Capability           `yaml:"capabilities"`
	Clients      map[client.ID]agentSettings `yaml:"clients"`
}

func decode(content []byte, manifestPath string) (Manifest, error) {
	reader := yaml.NewDecoder(bytes.NewReader(content))
	reader.KnownFields(true)
	var declared declaration

	if err := reader.Decode(&declared); err != nil {
		return Manifest{}, fmt.Errorf("decode YAML: %w", err)
	}

	if err := reader.Decode(new(any)); !errors.Is(err, io.EOF) {
		if err != nil {
			return Manifest{}, fmt.Errorf("trailing YAML: %w", err)
		}

		return Manifest{}, fmt.Errorf("expected exactly one YAML document")
	}

	if err := nonblank(declared.Version, "version"); err != nil {
		return Manifest{}, err
	}

	if declared.Version != "0.1" {
		return Manifest{}, fmt.Errorf("unsupported format version %q; expected \"0.1\"", declared.Version)
	}

	document := Manifest{
		Path: manifestPath,
		setup: spec.Setup{
			Agents: make(map[string]spec.Agent, len(declared.Agents)),
			Skills: make(map[string]spec.Skill, len(declared.Skills)),
			MCP:    make(map[string]spec.MCPServer, len(declared.MCP)),
		},
		clients: make(map[string]map[client.ID]agentSettings, len(declared.Agents)),
	}

	if declared.Instructions != nil {
		source, err := sourcePath(declared.Instructions.Source, "instructions.source")
		if err != nil {
			return Manifest{}, err
		}

		document.setup.Instructions = &spec.Instructions{Source: source}
	}

	names := make(map[string]string)

	for id, declaredAgent := range declared.Agents {
		field := "agents." + id

		if !validName(id) {
			return Manifest{}, fmt.Errorf("%s: invalid resource ID; expected lowercase hyphen-separated words, starting with a letter, at most 64 characters", field)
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
			Name:         name,
			Description:  declaredAgent.Description,
			Instructions: source,
			Capabilities: declaredAgent.Capabilities,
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

		if !validName(id) {
			return Manifest{}, fmt.Errorf("%s: invalid resource ID; use lowercase hyphen-separated words, at most 64 characters", field)
		}

		if err := spec.ValidateNativeName(name); err != nil {
			return Manifest{}, fmt.Errorf("%s.name: %w", field, err)
		}

		if previous, found := names[name]; found {
			return Manifest{}, fmt.Errorf("%s.name: duplicate native name %q, also used by mcp.%s", field, name, previous)
		}

		seenTools := make(map[string]bool)

		for _, tool := range declaredServer.Tools {
			if tool == "" || strings.ContainsAny(tool, "*\x00") || strings.TrimSpace(tool) != tool || seenTools[tool] {
				return Manifest{}, fmt.Errorf("%s.tools: expected unique explicit tool names without wildcards or surrounding whitespace", field)
			}

			seenTools[tool] = true
		}

		server := spec.MCPServer{
			Name:        name,
			Transport:   declaredServer.Transport,
			Command:     declaredServer.Command,
			Arguments:   declaredServer.Arguments,
			Environment: declaredServer.Environment,
			Install:     declaredServer.Install,
			Initialize:  declaredServer.Initialize,
			Tools:       declaredServer.Tools,
		}
		if err := mcp.Validate(server); err != nil {
			return Manifest{}, fmt.Errorf("%s: %w", field, err)
		}

		names[name] = id
		document.setup.MCP[id] = server
	}

	for id, declaredSkill := range declared.Skills {
		field := "skills." + id

		if !validName(id) {
			return Manifest{}, fmt.Errorf("%s: invalid resource ID; expected lowercase hyphen-separated words, starting with a letter, at most 64 characters", field)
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

	if document.setup.Instructions == nil && len(document.setup.Agents) == 0 && len(document.setup.Skills) == 0 && len(document.setup.MCP) == 0 {
		return Manifest{}, fmt.Errorf("at least one instruction, agent, skill or MCP resource is required")
	}

	return document, nil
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

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

func validName(value string) bool {
	return len(value) <= 64 && namePattern.MatchString(value)
}

func validateCapabilities(capabilities []spec.Capability, field string) error {
	for index, capability := range capabilities {
		if capability != "files.read" && capability != "files.find" && capability != "files.search" && capability != "files.write" {
			return fmt.Errorf("%s[%d]: unknown or unsupported capability %q", field, index, capability)
		}

		if slices.Contains(capabilities[:index], capability) {
			return fmt.Errorf("%s[%d]: duplicate capability %q", field, index, capability)
		}
	}

	return nil
}
