package mcp

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/spec"
)

// clientExpansion matches the forms a client may expand in a header string:
// ${...} on every interpolating client and the bare $NAME form Copilot CLI
// documents for its configuration values.
var clientExpansion = regexp.MustCompile(`\$[{A-Za-z_]`)

// validateHeaders keeps literal text literal on every client. Clients document
// no escape for their expansion forms, so literal text containing one could be
// rewritten when the client connects. Header names and the remaining value
// syntax belong to the client.
func validateHeaders(server spec.MCPServer) error {
	declared := make(map[string]string)

	for _, name := range slices.Sorted(maps.Keys(server.Headers)) {
		value := server.Headers[name]
		if strings.TrimSpace(name) == "" || !literal(name) || !literal(value) {
			return fmt.Errorf("headers must contain nonblank names and UTF-8 values without NUL")
		}

		if clientExpansion.MatchString(value) {
			return fmt.Errorf("headers.%s: literal values cannot contain ${ or $NAME; declare environment references in headersFrom", name)
		}

		// HTTP header names are case-insensitive; two spellings are one header.
		if previous, found := declared[strings.ToLower(name)]; found {
			return fmt.Errorf("headers.%s: header is also declared as %s", name, previous)
		}

		declared[strings.ToLower(name)] = "headers." + name
	}

	for _, name := range slices.Sorted(maps.Keys(server.HeadersFrom)) {
		if strings.TrimSpace(name) == "" || !literal(name) {
			return fmt.Errorf("headersFrom must contain nonblank names without NUL")
		}

		for _, segment := range server.HeadersFrom[name] {
			if !literal(segment.Literal) {
				return fmt.Errorf("headersFrom.%s: expected UTF-8 text without NUL", name)
			}

			if clientExpansion.MatchString(segment.Literal) {
				return fmt.Errorf("headersFrom.%s: literal text cannot contain $NAME; write references as ${env:NAME}", name)
			}
		}

		if previous, found := declared[strings.ToLower(name)]; found {
			return fmt.Errorf("headersFrom.%s: header is also declared as %s", name, previous)
		}

		declared[strings.ToLower(name)] = "headersFrom." + name
	}

	return nil
}
