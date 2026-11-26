package spec

import (
	"fmt"
	"slices"
	"strings"
)

// HeaderTemplate is an HTTP header value the client completes when it connects.
// The loader parses it once; adapters render segments in their native reference
// syntax instead of interpreting template text.
type HeaderTemplate []HeaderSegment

// HeaderSegment is literal text, or the environment variable named by Variable.
type HeaderSegment struct {
	Literal  string
	Variable string
}

// ParseHeaderTemplate splits literal text from ${env:NAME} references. No client
// documents an escape for its own placeholder syntax, so any other ${ sequence
// could not be kept literal and is rejected.
func ParseHeaderTemplate(value string) (HeaderTemplate, error) {
	var template HeaderTemplate

	for rest := value; rest != ""; {
		literal, reference, found := strings.Cut(rest, "${")
		if literal != "" {
			template = append(template, HeaderSegment{Literal: literal})
		}

		if !found {
			break
		}

		name, after, closed := strings.Cut(reference, "}")
		name, environment := strings.CutPrefix(name, "env:")

		// Native placeholders give ':' a meaning of their own, such as defaults.
		// Whitespace around the name would be written into native configuration
		// and name a variable nobody set.
		if !closed || !environment || name == "" || name != strings.TrimSpace(name) || strings.ContainsAny(name, "${:=\x00") {
			return nil, fmt.Errorf("references must be written as ${env:NAME}; any other ${ sequence is unsupported")
		}

		template = append(template, HeaderSegment{Variable: name})
		rest = after
	}

	if len(template.Variables()) == 0 {
		return nil, fmt.Errorf("requires at least one ${env:NAME} reference; declare literal values in headers")
	}

	return template, nil
}

// Variables lists the referenced environment variables once each, sorted.
func (template HeaderTemplate) Variables() []string {
	var variables []string

	for _, segment := range template {
		if segment.Variable != "" {
			variables = append(variables, segment.Variable)
		}
	}

	slices.Sort(variables)

	return slices.Compact(variables)
}

// Render joins literal text with each variable written by reference.
func (template HeaderTemplate) Render(reference func(variable string) string) string {
	var rendered strings.Builder

	for _, segment := range template {
		if segment.Variable != "" {
			rendered.WriteString(reference(segment.Variable))
			continue
		}

		rendered.WriteString(segment.Literal)
	}

	return rendered.String()
}
