package adapter

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/spec"
)

// PlainVariable names the variable of the client's environment that a plain
// stdio entry reads for an envFrom target: the target's first env: source,
// otherwise the variable named like the target. Plain entries have no
// credential store, so secret: sources cannot be read.
func PlainVariable(target string, sources spec.EnvironmentSources) string {
	for _, source := range sources {
		if name, found := strings.CutPrefix(source, "env:"); found {
			return name
		}
	}

	return target
}

// ReadsOwnName reports whether a plain stdio entry may read an envFrom target
// from the variable of the target's own name, which is all a client that
// forwards variables only under their own name can do.
func ReadsOwnName(target string, sources spec.EnvironmentSources) bool {
	return PlainVariable(target, sources) == target || slices.Contains(sources, "env:"+target)
}

// OwnNameTargets returns the envFrom targets of a plain stdio entry that reach
// the server in a client that passes variables only under their own name: a
// target whose own name is one of its env: sources or that has none. Every
// other target is a deviation.
func OwnNameTargets(clientName, id string, server spec.MCPServer, result *Compilation) []string {
	var targets []string

	for _, target := range slices.Sorted(maps.Keys(server.EnvironmentFrom)) {
		if ReadsOwnName(target, server.EnvironmentFrom[target]) {
			targets = append(targets, target)

			continue
		}

		variable := PlainVariable(target, server.EnvironmentFrom[target])
		result.Deviate(spec.MCPKind, id, fmt.Sprintf("%s can pass a variable to the server only under its own name; %s, which reads %s, is omitted and the server starts without it. To keep it, read the target from the variable of its own name (%s: env:%s).", clientName, target, variable, target, target))
	}

	return targets
}

// PlainEnvironment renders a plain stdio entry's env for a client that expands
// references in env values: literal values as declared and each envFrom target
// as reference(variable). Nil means the server declares neither.
func PlainEnvironment(server spec.MCPServer, reference func(variable string) string) map[string]string {
	if len(server.Environment) == 0 && len(server.EnvironmentFrom) == 0 {
		return nil
	}

	environment := maps.Clone(server.Environment)
	if environment == nil {
		environment = make(map[string]string, len(server.EnvironmentFrom))
	}

	for target, sources := range server.EnvironmentFrom {
		environment[target] = reference(PlainVariable(target, sources))
	}

	return environment
}

// CheckPlainStdio rejects a plain stdio entry the client would not start as
// declared: literal command, args or env text that matches the client's own
// expansion forms, which no client can escape, and an envFrom variable whose
// name would not survive the reference syntax. form names the expansion in
// errors.
func CheckPlainStdio(clientName string, server spec.MCPServer, expansion *regexp.Regexp, form string) error {
	expanded := func(field string) error {
		return fmt.Errorf("%s: %s expands %s in a plain stdio entry, so the text cannot stay literal; read variables through envFrom instead", field, clientName, form)
	}

	if expansion.MatchString(server.Command) {
		return expanded("command")
	}

	for index, argument := range server.Arguments {
		if expansion.MatchString(argument) {
			return expanded(fmt.Sprintf("args[%d]", index))
		}
	}

	for _, name := range slices.Sorted(maps.Keys(server.Environment)) {
		if expansion.MatchString(server.Environment[name]) {
			return expanded("env." + name)
		}
	}

	for _, target := range slices.Sorted(maps.Keys(server.EnvironmentFrom)) {
		variable := PlainVariable(target, server.EnvironmentFrom[target])
		if variable != strings.TrimSpace(variable) || strings.ContainsAny(variable, "${}:=") {
			return fmt.Errorf("envFrom.%s: %s cannot reference the variable %q in a plain stdio entry; use a name without whitespace, $, {, }, : or =", target, clientName, variable)
		}
	}

	return nil
}

// PlainEnvironmentDisclosures names the variables a plain stdio entry reads
// from the environment the client is launched from.
func PlainEnvironmentDisclosures(clientName string, variables []string) []string {
	if len(variables) == 0 {
		return nil
	}

	variables = slices.Sorted(slices.Values(variables))
	variables = slices.Compact(variables)

	if len(variables) == 1 {
		return []string{fmt.Sprintf("Set %s in the environment %s is launched from; the server it starts reads it from there. OpenLune does not read or store its value.", variables[0], clientName)}
	}

	return []string{fmt.Sprintf("Set %s in the environment %s is launched from; the server it starts reads them from there. OpenLune does not read or store their values.", strings.Join(variables, ", "), clientName)}
}

// PlainVariables lists the variables of the client's environment that the
// envFrom targets of a plain stdio entry read, one per target. It is nil for a
// server rendered through the launcher or over HTTP.
func PlainVariables(server spec.MCPServer) []string {
	var variables []string

	if server.Transport != "stdio" || server.Launcher != nil {
		return nil
	}

	for target, sources := range server.EnvironmentFrom {
		variables = append(variables, PlainVariable(target, sources))
	}

	return variables
}
