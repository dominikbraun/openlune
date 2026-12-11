package grokbuild

import (
	"fmt"
	"strings"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/spec"
)

// Grok Build encodes effort inside its model selector. Parse only when
// composing a separate effort request; otherwise leave native model syntax to
// the client.
func modelSettings(modelValue, effortValue *string, effortIsDefault bool) (adapter.Setting, adapter.Setting, string, error) {
	model := adapter.Setting{Inherited: modelValue == nil}
	effort := adapter.Setting{Inherited: effortValue == nil}
	if modelValue != nil {
		if err := spec.ValidateNativeName(*modelValue); err != nil {
			return model, effort, "", fmt.Errorf("model: %w", err)
		}

		model.Value = *modelValue
	}

	if effortValue == nil {
		return model, effort, model.Value, nil
	}

	if err := spec.ValidateNativeName(*effortValue); err != nil {
		return model, effort, "", fmt.Errorf("effort: %w", err)
	}

	if strings.ContainsAny(*effortValue, "[],\r\n") {
		return model, effort, "", fmt.Errorf("effort %q cannot be represented as a Grok Build model parameter value", *effortValue)
	}

	effort.Value = *effortValue
	if modelValue == nil || strings.TrimSpace(model.Value) == "inherit" {
		return model, effort, "", fmt.Errorf("effort requires an explicit model ID: Grok Build encodes effort in model[effort=value] rather than an independent setting")
	}

	base, parameters, found := strings.Cut(model.Value, "[")
	if !found {
		return model, effort, model.Value + "[effort=" + effort.Value + "]", nil
	}

	parameters, closed := strings.CutSuffix(parameters, "]")
	if !closed || strings.ContainsAny(parameters, "[]") || strings.TrimSpace(base) == "" || strings.TrimSpace(base) == "inherit" {
		return model, effort, "", fmt.Errorf("model %q cannot compose effort; use a concrete model ID with an optional trailing [id=value,...] parameter group", model.Value)
	}

	hasEffort := false
	for _, parameter := range strings.Split(parameters, ",") {
		key, value, assigned := strings.Cut(parameter, "=")
		if strings.TrimSpace(key) != "effort" {
			continue
		}

		if effortIsDefault && assigned {
			return model, adapter.Setting{Inherited: true}, model.Value, nil
		}

		if !assigned || value != effort.Value {
			return model, effort, "", fmt.Errorf("effort %q conflicts with the effort parameter in model %q", effort.Value, model.Value)
		}

		hasEffort = true
	}

	if hasEffort {
		return model, effort, model.Value, nil
	}

	if parameters != "" {
		parameters += ","
	}

	return model, effort, base + "[" + parameters + "effort=" + effort.Value + "]", nil
}
