package adapter

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/spec"
)

// NativeHeaders renders an HTTP server's headers for a client that interpolates
// environment references inside header strings. reference writes one variable
// in the client's syntax. Nil means the server declares no headers.
func NativeHeaders(server spec.MCPServer, reference func(variable string) string) map[string]string {
	if len(server.Headers) == 0 && len(server.HeadersFrom) == 0 {
		return nil
	}

	headers := maps.Clone(server.Headers)
	if headers == nil {
		headers = make(map[string]string, len(server.HeadersFrom))
	}

	for name, template := range server.HeadersFrom {
		headers[name] = template.Render(reference)
	}

	return headers
}

// HeaderEnvironmentDisclosures names the variables the client must find in its
// own environment for the rendered templates. OpenLune never reads them, and a
// desktop client does not inherit the contributor's shell.
func HeaderEnvironmentDisclosures(clientName string, rendered map[string]spec.HeaderTemplate) []string {
	var variables []string

	for _, template := range rendered {
		variables = append(variables, template.Variables()...)
	}

	if len(variables) == 0 {
		return nil
	}

	slices.Sort(variables)
	variables = slices.Compact(variables)

	return []string{fmt.Sprintf("Set %s in the environment %s is launched from; it reads header values there when it connects. OpenLune does not read or store them.", strings.Join(variables, ", "), clientName)}
}
