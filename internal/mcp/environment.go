package mcp

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/credentialstore"
	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/processenv"
	"github.com/dominikbraun/openlune/internal/spec"
)

func environmentName(name string) bool {
	return name != "" && literal(name) && !strings.ContainsRune(name, '=')
}

// Validate references without consulting the launcher's environment. Placeholder
// values let managed targets follow the same isolation rules as literal env.
func validateEnvironmentFrom(environment map[string]string, sources map[string]spec.EnvironmentSources, managed bool) error {
	targets := make(map[string]string, len(sources))
	literalNames := processenv.Values(environment)

	for target, references := range sources {
		if len(references) == 0 {
			return fmt.Errorf("envFrom variable %q requires a reference or nonempty list of references", target)
		}

		canonical := make([]string, 0, len(references))

		for _, reference := range references {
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

			if kind == "env" {
				reference = "env:" + processenv.Key(source)
			}

			canonical = append(canonical, reference)
		}

		if _, exists := literalNames[processenv.Key(target)]; exists {
			return fmt.Errorf("environment variable %q is declared in both env and envFrom", target)
		}

		// Quoting preserves list boundaries and remains a valid literal for target checks.
		targets[target] = fmt.Sprintf("%q", canonical)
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
func resolveEnvironmentFrom(id string, sources map[string]spec.EnvironmentSources, secrets credentialstore.Store) (map[string]string, error) {
	resolved := make(map[string]string, len(sources))

	for _, target := range slices.Sorted(maps.Keys(sources)) {
		references := sources[target]

		for _, reference := range references {
			kind, source, _ := strings.Cut(reference, ":")
			var value string

			if kind == "secret" {
				var err error
				value, err = secrets.Get(source)
				if err != nil {
					safe := credentialstore.SafeError(err)
					if errors.Is(safe, credentialstore.ErrNotFound) {
						continue
					}

					return nil, fmt.Errorf("read secret for MCP server %s envFrom target %q, source %q: %s", id, target, reference, safe)
				}
			} else {
				var exists bool
				value, exists = os.LookupEnv(source)
				if !exists {
					continue
				}
			}

			if !literal(value) {
				return nil, fmt.Errorf("MCP server %s envFrom target %q: source %q must contain UTF-8 without NUL", id, target, reference)
			}

			resolved[target] = value
			break
		}

		if _, exists := resolved[target]; !exists {
			remedies := make([]string, 0, len(references))

			for _, reference := range references {
				kind, source, _ := strings.Cut(reference, ":")
				if kind == "env" {
					remedies = append(remedies, fmt.Sprintf("set %q in the inherited launcher process environment", source))
				} else {
					remedies = append(remedies, fmt.Sprintf("run openlune secret set %q", source))
				}
			}

			return nil, fmt.Errorf("MCP server %s envFrom target %q: all sources are missing or unset; attempted %q; %s", id, target, references, strings.Join(remedies, "; or "))
		}
	}

	return resolved, nil
}
