// Package provision asks mise to install tools, then records how to
// launch them. It does not load manifests or write AI-client configuration.
package provision

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/processenv"
	"github.com/dominikbraun/openlune/internal/spec"
)

// Recipe declares tools, their installation environment and how to launch a
// command. Tools keep their order in mise configuration. EnvironmentFrom holds
// only references; their values are resolved for each install and never saved.
// NewInstallation copies slices and maps so callers can change their
// declarations without changing the saved installation inputs.
type Recipe struct {
	Tools           []mise.ToolRequirement             `json:"tools"`
	Environment     map[string]string                  `json:"environment,omitempty"`
	EnvironmentFrom map[string]spec.EnvironmentSources `json:"environmentFrom,omitempty"`
	Launch          LaunchSpec                         `json:"launch"`
}

// LaunchSpec names an installed command, its arguments and environment values.
// Values are used literally. Callers cannot override the managed HOME, PATH or
// MISE_* variables. These settings do not affect tool installation identity.
type LaunchSpec struct {
	Command     string            `json:"command"`
	Arguments   []string          `json:"arguments,omitempty"`
	Environment map[string]string `json:"environment,omitempty"`
}

// Validate checks literal recipe inputs without resolving or installing tools.
// Mise owns the meaning of tool identifiers and version requests.
func (recipe Recipe) Validate() error {
	if err := mise.ValidateTools(recipe.Tools); err != nil {
		return err
	}

	if err := mise.ValidateEnvironment(recipe.Environment); err != nil {
		return fmt.Errorf("install %w", err)
	}

	return recipe.Launch.Validate()
}

// Validate checks literal managed launch settings without command discovery.
func (launch LaunchSpec) Validate() error {
	if !safeRelative(launch.Command) || strings.ContainsAny(launch.Command, `/\`) {
		return fmt.Errorf("launch command %q must name an installed executable", launch.Command)
	}

	for _, argument := range launch.Arguments {
		if !literalValue(argument) {
			return fmt.Errorf("launch arguments must be UTF-8 without NUL")
		}
	}

	if err := mise.ValidateEnvironment(launch.Environment); err != nil {
		return fmt.Errorf("launch %w", err)
	}

	return nil
}

func literalValue(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, '\x00')
}

func (recipe Recipe) clone() Recipe {
	recipe.Tools = slices.Clone(recipe.Tools)
	recipe.Environment = maps.Clone(recipe.Environment)
	recipe.EnvironmentFrom = spec.CloneEnvironmentFrom(recipe.EnvironmentFrom)
	recipe.Launch.Arguments = slices.Clone(recipe.Launch.Arguments)
	recipe.Launch.Environment = maps.Clone(recipe.Launch.Environment)

	return recipe
}

// Installation records declared inputs, host and acquisition provenance.
// Format 2 identity uses ordered tool requirements, install environment
// declarations and host. Acquisition
// provenance is informational. Moving version requests reuse an existing valid
// environment until explicit manual replacement.
//
// Checkout is the canonical repository root when storage is shared between
// checkouts. It is part of the identity, so each checkout keeps its own
// installation and managed HOME, and a moved checkout installs again.
type Installation struct {
	FormatVersion int    `json:"version"`
	MiseVersion   string `json:"miseVersion"`
	Platform      string `json:"platform"`
	Checkout      string `json:"checkout,omitempty"`
	Recipe        Recipe `json:"recipe"`
}

// NewInstallation copies declared inputs without reading files or running mise.
func NewInstallation(recipe Recipe) (Installation, error) {
	installation := Installation{
		FormatVersion: 2,
		MiseVersion:   mise.TestedMiseVersion,
		Platform:      mise.Platform,
		Recipe:        recipe.clone(),
	}

	return installation, installation.Validate()
}

func digest(content []byte) string { return fmt.Sprintf("%x", sha256.Sum256(content)) }

func (installation Installation) Validate() error {
	if installation.FormatVersion != 2 {
		return fmt.Errorf("unsupported local installation format %d", installation.FormatVersion)
	}

	if installation.Platform != mise.Platform {
		return fmt.Errorf("unsupported local installation host %q; current host is %s", installation.Platform, mise.Platform)
	}

	return installation.Recipe.Validate()
}

// Identity returns the SHA-256 of the local installation inputs. It reads and
// writes no files and does not resolve any requested versions.
func (installation Installation) Identity() (string, error) {
	if err := installation.Validate(); err != nil {
		return "", err
	}

	content, err := installation.identityInputs()
	if err != nil {
		return "", err
	}

	return digest(content), nil
}

// identityInputs encodes what selects an installation. Install environment
// keys, envFrom targets and env: sources use host key semantics, so a
// case-only rename on Windows keeps the installation. Omitted install
// environment keeps the identity of tool-only installations.
func (installation Installation) identityInputs() ([]byte, error) {
	sources := make(map[string]spec.EnvironmentSources, len(installation.Recipe.EnvironmentFrom))

	for target, references := range installation.Recipe.EnvironmentFrom {
		keyed := make(spec.EnvironmentSources, 0, len(references))

		for _, reference := range references {
			if source, isEnvironment := strings.CutPrefix(reference, "env:"); isEnvironment {
				reference = "env:" + processenv.Key(source)
			}

			keyed = append(keyed, reference)
		}

		sources[processenv.Key(target)] = keyed
	}

	return json.Marshal(struct {
		Platform        string                             `json:"platform"`
		Checkout        string                             `json:"checkout,omitempty"`
		Tools           []mise.ToolRequirement             `json:"tools"`
		Environment     map[string]string                  `json:"environment,omitempty"`
		EnvironmentFrom map[string]spec.EnvironmentSources `json:"environmentFrom,omitempty"`
	}{
		Platform:        installation.Platform,
		Checkout:        installation.Checkout,
		Tools:           installation.Recipe.Tools,
		Environment:     processenv.Values(installation.Recipe.Environment),
		EnvironmentFrom: sources,
	})
}
