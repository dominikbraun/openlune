package copilotcli

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"text/template"
)

//go:embed agent.md.tmpl
var agentTemplateSource string

// Parsed once and only executed afterward; each render owns its output buffer.
var agentTemplate = template.Must(template.New("agent.md").Funcs(template.FuncMap{
	"json": encodeMetadata,
}).Parse(agentTemplateSource))

// agentProfile contains native values after validation and capability mapping.
// InheritTools distinguishes omitted tools from an explicit list.
type agentProfile struct {
	Name         string
	Description  string
	Tools        []string
	InheritTools bool
	Instructions string
}

func renderAgent(profile agentProfile) ([]byte, error) {
	var output bytes.Buffer

	if err := agentTemplate.Execute(&output, profile); err != nil {
		return nil, fmt.Errorf("render agent profile: %w", err)
	}

	return output.Bytes(), nil
}

func encodeMetadata(value any) (string, error) {
	// JSON strings and arrays are valid YAML; encode data before interpolation.
	encoded, err := json.Marshal(value)

	return string(encoded), err
}
