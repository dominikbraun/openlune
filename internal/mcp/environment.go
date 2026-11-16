package mcp

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/credentialstore"
	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/processenv"
)

func environmentName(name string) bool {
	return name != "" && literal(name) && !strings.ContainsRune(name, '=')
}

// Validate references without consulting the launcher's environment. Placeholder
// values let managed targets follow the same isolation rules as literal env.
func validateEnvironmentFrom(environment, sources map[string]string, managed bool) error {
	targets := make(map[string]string, len(sources))
	literalNames := processenv.Values(environment)

	for target, reference := range sources {
		kind, source, supported := strings.Cut(reference, ":")
		if !supported || kind != "env" && kind != "secret" {
			return fmt.Errorf("envFrom variable %q requires an env:SOURCE reference or secret:NAME reference", target)
		}

		if !environmentName(target) || kind == "env" && !environmentName(source) {
			return fmt.Errorf("envFrom variable %q requires a nonempty env source name; names must be UTF-8 without = or NUL", target)
		}

		if kind == "secret" && !credentialstore.ValidName(source) {
			return fmt.Errorf("envFrom variable %q requires a nonempty secret name containing UTF-8 without control characters", target)
		}

		if _, exists := literalNames[processenv.Key(target)]; exists {
			return fmt.Errorf("environment variable %q is declared in both env and envFrom", target)
		}

		targets[target] = reference
		if kind == "env" {
			targets[target] = "env:" + processenv.Key(source)
		}
	}

	if err := processenv.ValidateAliases(targets); err != nil {
		return fmt.Errorf("envFrom: %w", err)
	}

	if managed {
		if err := mise.ValidateEnvironment(targets); err != nil {
			return fmt.Errorf("envFrom: %w", err)
		}
	}

	return nil
}

// Resolve only for execution. Returned values belong to the child environment,
// never to declarations, installation records or saved launch state.
func resolveEnvironmentFrom(id string, sources map[string]string, secrets credentialstore.Store) (map[string]string, error) {
	resolved := make(map[string]string, len(sources))

	for _, target := range slices.Sorted(maps.Keys(sources)) {
		reference := sources[target]
		kind, source, _ := strings.Cut(reference, ":")
		var value string

		if kind == "secret" {
			var err error
			value, err = secrets.Get(source)
			if err != nil {
				return nil, fmt.Errorf("read secret for MCP server %s envFrom target %q, secret %q: %s", id, target, source, credentialstore.SafeError(err))
			}
		} else {
			var exists bool
			value, exists = os.LookupEnv(source)
			if !exists {
				return nil, fmt.Errorf("MCP server %s envFrom target %q: source %q is unset in the launcher process environment", id, target, reference)
			}
		}

		if !literal(value) {
			return nil, fmt.Errorf("MCP server %s envFrom target %q: source %q must contain UTF-8 without NUL", id, target, reference)
		}

		resolved[target] = value
	}

	return resolved, nil
}
