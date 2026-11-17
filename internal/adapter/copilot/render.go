package copilot

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"text/template"

	"github.com/dominikbraun/openlune/internal/adapter"
)

// The Markdown loader uses reasoning-effort, despite the documented camelCase
// field: https://github.com/github/copilot-cli/issues/4963
//
//go:embed agent.md.tmpl
var agentTemplateSource string

// Parsed once and only executed afterward; each render owns its output buffer.
var agentTemplate = template.Must(template.New("agent.md").Funcs(template.FuncMap{
	"json": encodeMetadata,
}).Parse(agentTemplateSource))

// agentProfile contains native values after validation and capability mapping.
// Inheritance flags determine which native fields are omitted.
type agentProfile struct {
	Name         string
	Description  string
	Tools        []string
	InheritTools bool
	Model        adapter.Setting
	Effort       adapter.Setting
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
