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

// ResolveInstallEnvironment resolves install envFrom references from apply's
// environment immediately before mise install. Returned values belong to that
// process environment, never to installation records or review output.
func ResolveInstallEnvironment(id string, sources map[string]spec.EnvironmentSources, secrets credentialstore.Store) (map[string]string, error) {
	return resolveSources(id, "install envFrom", "the environment that runs openlune apply", sources, secrets)
}

// Resolve only for execution. Returned values belong to the child environment,
// never to declarations, installation records or saved launch state.
func resolveEnvironmentFrom(id string, sources map[string]spec.EnvironmentSources, secrets credentialstore.Store) (map[string]string, error) {
	return resolveSources(id, "envFrom", "the inherited launcher process environment", sources, secrets)
}

// resolveSources names the declaring field and the environment env: references
// read in errors, so contributors know where to supply a missing value.
func resolveSources(id, field, origin string, sources map[string]spec.EnvironmentSources, secrets credentialstore.Store) (map[string]string, error) {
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

					return nil, fmt.Errorf("read secret for MCP server %s %s target %q, source %q: %s", id, field, target, reference, safe)
				}
			} else {
				var exists bool
				value, exists = os.LookupEnv(source)
				if !exists {
					continue
				}
			}

			if !literal(value) {
				return nil, fmt.Errorf("MCP server %s %s target %q: source %q must contain UTF-8 without NUL", id, field, target, reference)
			}

			resolved[target] = value
			break
		}

		if _, exists := resolved[target]; !exists {
			remedies := make([]string, 0, len(references))

			for _, reference := range references {
				kind, source, _ := strings.Cut(reference, ":")
				if kind == "env" {
					remedies = append(remedies, fmt.Sprintf("set %q in %s", source, origin))
				} else {
					remedies = append(remedies, fmt.Sprintf("run openlune secret set %q", source))
				}
			}

			return nil, fmt.Errorf("MCP server %s %s target %q: all sources are missing or unset; attempted %q; %s", id, field, target, references, strings.Join(remedies, "; or "))
		}
	}

	return resolved, nil
}

// CredentialGap is a launch target with secret: references, none of which was
// found in the credential store.
type CredentialGap struct {
	ServerID   string
	Target     string
	References spec.EnvironmentSources
	// Unchecked is the store's failure category when it could not answer.
	Unchecked error
}

// ClientEnvironment reports whether the target has an env: reference. The
// launching client's environment may then set it, which only that client can see.
func (gap CredentialGap) ClientEnvironment() bool {
	return slices.ContainsFunc(gap.References, func(reference string) bool {
		return strings.HasPrefix(reference, "env:")
	})
}

// Missing reports a gap that only storing a credential closes: the store
// answered and no env: reference can stand in.
func (gap CredentialGap) Missing() bool {
	return gap.Unchecked == nil && !gap.ClientEnvironment()
}

// Message names the target, its references and the setup commands, without the
// server, which callers show as context.
func (gap CredentialGap) Message() string {
	var secrets, variables, commands []string

	for _, reference := range gap.References {
		kind, source, _ := strings.Cut(reference, ":")
		if kind == "env" {
			variables = append(variables, fmt.Sprintf("%q", source))
		} else {
			secrets = append(secrets, fmt.Sprintf("%q", source))
			commands = append(commands, fmt.Sprintf("openlune secret set %q", source))
		}
	}

	subject, state := "secret "+secrets[0], " is not stored"
	if len(secrets) != 1 {
		subject, state = "secrets "+strings.Join(secrets, ", "), " are not stored"
	}

	command := strings.Join(commands, " or ")

	switch {
	case gap.Unchecked != nil:
		return fmt.Sprintf("target %q: could not check %s: %s", gap.Target, subject, gap.Unchecked)
	case len(variables) != 0:
		return fmt.Sprintf("target %q: %s; the launch works only if the client's environment sets %s, otherwise run %s", gap.Target, subject+state, strings.Join(variables, " or "), command)
	default:
		return fmt.Sprintf("target %q: %s; run %s", gap.Target, subject+state, command)
	}
}

// CredentialGaps looks up the secret: references of each server's launch
// targets. A target is satisfied when any of them is stored. It reports
// presence only and never resolves env: references. Nil secrets uses the OS store.
func CredentialGaps(servers []ServerPlan, secrets credentialstore.Store) []CredentialGap {
	if secrets == nil {
		secrets = credentialstore.OS{}
	}

	type presence struct {
		exists bool
		err    error
	}

	// Servers often share a credential; ask the store once per name.
	checked := make(map[string]presence)
	var gaps []CredentialGap

	for _, server := range servers {
		for _, target := range slices.Sorted(maps.Keys(server.EnvironmentFrom)) {
			gap := CredentialGap{
				ServerID:   server.ID,
				Target:     target,
				References: server.EnvironmentFrom[target],
			}
			referenced, stored := false, false

			for _, reference := range gap.References {
				kind, name, _ := strings.Cut(reference, ":")
				if kind != "secret" {
					continue
				}

				referenced = true

				result, known := checked[name]
				if !known {
					result.exists, result.err = credentialstore.Exists(secrets, name)
					checked[name] = result
				}

				if result.exists {
					stored = true
					break
				}

				if gap.Unchecked == nil {
					gap.Unchecked = result.err
				}
			}

			if referenced && !stored {
				gaps = append(gaps, gap)
			}
		}
	}

	return gaps
}
