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
	"github.com/dominikbraun/openlune/internal/spec"
)

type decoder struct {
	path string
}

func (d decoder) failure(node *yaml.Node, field, message string) error {
	return fmt.Errorf("manifest %q: %s (line %d, column %d): %s", d.path, field, node.Line, node.Column, message)
}

func (d decoder) decode(content []byte) (Manifest, error) {
	reader := yaml.NewDecoder(bytes.NewReader(content))
	var node yaml.Node

	if err := reader.Decode(&node); err != nil {
		return Manifest{}, fmt.Errorf("manifest %q: decode YAML: %w", d.path, err)
	}

	var extra yaml.Node

	if err := reader.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return Manifest{}, fmt.Errorf("manifest %q: trailing YAML: %w", d.path, err)
		}

		return Manifest{}, fmt.Errorf("manifest %q: expected exactly one YAML document", d.path)
	}

	if len(node.Content) != 1 {
		return Manifest{}, fmt.Errorf("manifest %q: expected one YAML mapping", d.path)
	}

	root := node.Content[0]

	if err := d.checkNodes(root, "$"); err != nil {
		return Manifest{}, err
	}

	fields, err := d.object(root, "$", "version", "instructions", "agents")

	if err != nil {
		return Manifest{}, err
	}

	version, err := d.requiredString(fields, root, "version", "version")

	if err != nil {
		return Manifest{}, err
	}

	if version != "0.1" {
		return Manifest{}, d.failure(fields["version"], "version", fmt.Sprintf("unsupported format version %q; expected \"0.1\"", version))
	}

	document := Manifest{
		Path:    d.path,
		Content: bytes.Clone(content),
		setup: spec.Setup{
			Agents: make(map[string]spec.Agent),
		},
		clients: make(map[string]map[client.ID]agentSettings),
	}

	if instructions, exists := fields["instructions"]; exists {
		values, err := d.object(instructions, "instructions", "source")

		if err != nil {
			return Manifest{}, err
		}

		source, err := d.source(values, instructions, "source", "instructions.source")

		if err != nil {
			return Manifest{}, err
		}

		document.setup.Instructions = &spec.Instructions{Source: source}
	}

	if agents, exists := fields["agents"]; exists {
		if _, err := d.object(agents, "agents"); err != nil {
			return Manifest{}, err
		}

		names := make(map[string]string)

		for i := 0; i < len(agents.Content); i += 2 {
			key, value := agents.Content[i], agents.Content[i+1]
			id := key.Value
			field := "agents." + id

			if !validName(id) {
				return Manifest{}, d.failure(key, field, "invalid resource ID; expected lowercase hyphen-separated words, starting with a letter, at most 64 characters")
			}

			agent, settings, err := d.agent(value, id)

			if err != nil {
				return Manifest{}, err
			}

			if previous, exists := names[agent.Name]; exists {
				return Manifest{}, d.failure(value, field+".name", fmt.Sprintf("duplicate native name %q, also used by agents.%s", agent.Name, previous))
			}

			names[agent.Name] = id
			document.setup.Agents[id] = agent
			document.clients[id] = settings
		}
	}

	if document.setup.Instructions == nil && len(document.setup.Agents) == 0 {
		return Manifest{}, d.failure(root, "$", "at least one instruction or agent resource is required")
	}

	return document, nil
}

// Inspect before conversion: decoding directly into Go values can coerce
// scalars or lose omission, duplicate keys, and node locations.
func (d decoder) checkNodes(node *yaml.Node, field string) error {
	if node.Anchor != "" || node.Kind == yaml.AliasNode {
		return d.failure(node, field, "YAML anchors and aliases are unsupported")
	}

	if node.Tag == "!!null" {
		return d.failure(node, field, "explicit null is unsupported; omit the field instead")
	}

	if !slices.Contains([]string{"!!map", "!!seq", "!!str", "!!int", "!!float", "!!bool", "!!timestamp", "!!binary"}, node.Tag) {
		return d.failure(node, field, "unsupported YAML tag or merge key "+node.Tag)
	}

	if node.Kind == yaml.MappingNode {
		seen := make(map[string]*yaml.Node)

		for i := 0; i < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			child := field + "." + key.Value

			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || key.Anchor != "" {
				return d.failure(key, field, "mapping keys must be strings without anchors or merge syntax")
			}

			if previous, exists := seen[key.Value]; exists {
				return d.failure(key, child, fmt.Sprintf("duplicate key %q (first declared at line %d)", key.Value, previous.Line))
			}

			seen[key.Value] = key

			if err := d.checkNodes(value, child); err != nil {
				return err
			}
		}
	} else {
		for index, child := range node.Content {
			if err := d.checkNodes(child, fmt.Sprintf("%s[%d]", field, index)); err != nil {
				return err
			}
		}
	}

	return nil
}

// No allowed names means a resource/client map with keys checked by its caller.
func (d decoder) object(node *yaml.Node, field string, allowed ...string) (map[string]*yaml.Node, error) {
	if node.Kind != yaml.MappingNode {
		return nil, d.failure(node, field, "expected a mapping")
	}

	values := make(map[string]*yaml.Node, len(node.Content)/2)

	for i := 0; i < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]

		if len(allowed) != 0 && !slices.Contains(allowed, key.Value) {
			message := fmt.Sprintf("unknown or unsupported field %q", key.Value)

			if strings.HasPrefix(field, "agents.") && (key.Value == "model" || key.Value == "effort") {
				message += "; move this setting under agents.<id>.clients.<client>." + key.Value
			}

			return nil, d.failure(key, field+"."+key.Value, message)
		}

		values[key.Value] = value
	}

	return values, nil
}

func (d decoder) string(node *yaml.Node, field string) (string, error) {
	if node.Kind != yaml.ScalarNode || node.Tag != "!!str" || strings.TrimSpace(node.Value) == "" {
		return "", d.failure(node, field, "expected a nonblank string (quote numeric values)")
	}

	return node.Value, nil
}

func (d decoder) requiredString(values map[string]*yaml.Node, parent *yaml.Node, key, field string) (string, error) {
	node, exists := values[key]

	if !exists {
		return "", d.failure(parent, field, "required field is missing")
	}

	return d.string(node, field)
}

func (d decoder) source(values map[string]*yaml.Node, parent *yaml.Node, key, field string) (spec.Source, error) {
	value, err := d.requiredString(values, parent, key, field)

	if err != nil {
		return spec.Source{}, err
	}

	cleaned, err := relativePath(value)

	if err != nil {
		return spec.Source{}, d.failure(values[key], field, err.Error())
	}

	return spec.Source{Path: cleaned}, nil
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

func validName(value string) bool {
	return len(value) <= 64 && namePattern.MatchString(value)
}

func (d decoder) capabilities(node *yaml.Node, field string) ([]spec.Capability, error) {
	if node.Kind != yaml.SequenceNode {
		return nil, d.failure(node, field, "expected a list of capabilities")
	}

	capabilities := make([]spec.Capability, 0, len(node.Content))

	for index, entry := range node.Content {
		entryField := fmt.Sprintf("%s[%d]", field, index)
		value, err := d.string(entry, entryField)

		if err != nil {
			return nil, err
		}

		capability := spec.Capability(value)

		if value != "files.read" && value != "files.find" && value != "files.search" {
			return nil, d.failure(entry, entryField, fmt.Sprintf("unknown or unsupported capability %q", value))
		}

		if slices.Contains(capabilities, capability) {
			return nil, d.failure(entry, entryField, "duplicate capability "+value)
		}

		capabilities = append(capabilities, capability)
	}

	return capabilities, nil
}

func (d decoder) agent(node *yaml.Node, id string) (spec.Agent, map[client.ID]agentSettings, error) {
	field := "agents." + id
	values, err := d.object(node, field, "name", "description", "instructions", "capabilities", "clients")

	if err != nil {
		return spec.Agent{}, nil, err
	}

	agent := spec.Agent{Name: id}

	if name, exists := values["name"]; exists {
		agent.Name, err = d.string(name, field+".name")

		if err != nil {
			return spec.Agent{}, nil, err
		}

		if !validName(agent.Name) {
			return spec.Agent{}, nil, d.failure(name, field+".name", "invalid native name; use the resource ID syntax (at most 64 characters)")
		}
	}

	agent.Description, err = d.requiredString(values, node, "description", field+".description")

	if err != nil {
		return spec.Agent{}, nil, err
	}

	agent.Instructions, err = d.source(values, node, "instructions", field+".instructions")

	if err != nil {
		return spec.Agent{}, nil, err
	}

	if capabilities, exists := values["capabilities"]; exists {
		agent.Capabilities, err = d.capabilities(capabilities, field+".capabilities")

		if err != nil {
			return spec.Agent{}, nil, err
		}
	}

	settings := make(map[client.ID]agentSettings)
	clients, exists := values["clients"]

	if !exists {
		return agent, settings, nil
	}

	if _, err := d.object(clients, field+".clients"); err != nil {
		return spec.Agent{}, nil, err
	}

	for i := 0; i < len(clients.Content); i += 2 {
		key, value := clients.Content[i], clients.Content[i+1]
		clientID := client.ID(key.Value)
		clientField := field + ".clients." + key.Value

		if !clientID.Valid() {
			return spec.Agent{}, nil, d.failure(key, clientField, "unknown client")
		}

		clientValues, err := d.object(value, clientField, "capabilities", "model", "effort")

		if err != nil {
			return spec.Agent{}, nil, err
		}

		clientSettings := agentSettings{}

		if capabilities, exists := clientValues["capabilities"]; exists {
			clientSettings.Capabilities, err = d.capabilities(capabilities, clientField+".capabilities")

			if err != nil {
				return spec.Agent{}, nil, err
			}
		}

		for _, setting := range []string{"model", "effort"} {
			if settingNode, exists := clientValues[setting]; exists {
				settingValue, err := d.string(settingNode, clientField+"."+setting)

				if err != nil {
					return spec.Agent{}, nil, err
				}

				if setting == "model" {
					clientSettings.Model = &settingValue
				} else {
					clientSettings.Effort = &settingValue
				}
			}
		}

		settings[clientID] = clientSettings
	}

	return agent, settings, nil
}
