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
)

const recipeRevision = "mise-install-v2"

// Recipe declares tools and how to launch a command. Tools keep their order in
// mise configuration. NewInstallation copies slices and maps so callers can change
// their declarations without changing the saved installation inputs.
type Recipe struct {
	Tools  []mise.ToolRequirement `json:"tools"`
	Launch LaunchSpec             `json:"launch"`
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

	return mise.ValidateEnvironment(launch.Environment)
}

func literalValue(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, '\x00')
}

func (recipe Recipe) clone() Recipe {
	recipe.Tools = slices.Clone(recipe.Tools)
	recipe.Launch.Arguments = slices.Clone(recipe.Launch.Arguments)
	recipe.Launch.Environment = maps.Clone(recipe.Launch.Environment)

	return recipe
}

// Installation records declared inputs, host and acquisition provenance.
// Format 2 identity uses only ordered tool requirements and host. It records no resolved dependency graph. Moving version
// requests reuse an existing valid environment until explicit manual replacement.
type Installation struct {
	FormatVersion  int    `json:"version"`
	RecipeRevision string `json:"recipeRevision"`
	MiseVersion    string `json:"miseVersion"`
	Platform       string `json:"platform"`
	Recipe         Recipe `json:"recipe"`
}

// NewInstallation copies declared inputs without reading files or running mise.
func NewInstallation(recipe Recipe) (Installation, error) {
	installation := Installation{
		FormatVersion:  2,
		RecipeRevision: recipeRevision,
		MiseVersion:    mise.TestedMiseVersion,
		Platform:       mise.Platform,
		Recipe:         recipe.clone(),
	}

	return installation, installation.Validate()
}

func digest(content []byte) string { return fmt.Sprintf("%x", sha256.Sum256(content)) }

func (installation Installation) Validate() error {
	if installation.FormatVersion != 1 && installation.FormatVersion != 2 {
		return fmt.Errorf("unsupported local installation format %d; inspect and move the installation aside before applying again", installation.FormatVersion)
	}

	if installation.Platform != mise.Platform {
		return fmt.Errorf("unsupported local installation host %q; current host is %s", installation.Platform, mise.Platform)
	}

	if installation.RecipeRevision == "" || installation.MiseVersion == "" {
		return fmt.Errorf("local installation is missing acquisition provenance; inspect the installation before applying again")
	}

	return installation.Recipe.Validate()
}

// Identity returns the SHA-256 of the local installation inputs. It reads and
// writes no files and does not resolve any requested versions.
func (installation Installation) Identity() (string, error) {
	if err := installation.Validate(); err != nil {
		return "", err
	}

	var inputs any = installation
	if installation.FormatVersion == 2 {
		inputs = struct {
			Platform string                 `json:"platform"`
			Tools    []mise.ToolRequirement `json:"tools"`
		}{
			Platform: installation.Platform,
			Tools:    installation.Recipe.Tools,
		}
	}

	content, err := json.Marshal(inputs)
	if err != nil {
		return "", err
	}

	return digest(content), nil
}
