// Package provision asks mise to resolve and install tools, then records how to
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
	"github.com/dominikbraun/openlune/internal/state"
)

const recipeRevision = "mise-tools-v1"

// Recipe declares tools and how to launch a command. Tools keep their order in
// mise configuration. Resolution copies slices and maps so the caller can change
// them without changing the resolved recipe.
type Recipe struct {
	Tools  []mise.ToolRequirement `json:"tools"`
	Launch LaunchSpec             `json:"launch"`
}

// LaunchSpec names an installed command, its arguments and environment values.
// Values are used literally. Callers cannot override the managed HOME, PATH or
// MISE_* variables. The lock includes these settings and saves them for launch.
type LaunchSpec struct {
	Command     string            `json:"command"`
	Arguments   []string          `json:"arguments,omitempty"`
	Environment map[string]string `json:"environment,omitempty"`
}

func (recipe Recipe) validate() error {
	if err := mise.ValidateTools(recipe.Tools); err != nil {
		return err
	}

	if !safeRelative(recipe.Launch.Command) || strings.Contains(recipe.Launch.Command, "/") {
		return fmt.Errorf("launch command %q must name an installed executable", recipe.Launch.Command)
	}

	for _, argument := range recipe.Launch.Arguments {
		if !literalValue(argument) {
			return fmt.Errorf("launch arguments must be UTF-8 without NUL")
		}
	}

	return mise.ValidateEnvironment(recipe.Launch.Environment)
}

// Validate checks the recipe's structure without resolving or installing tools.
// Mise owns the meaning of tool identifiers and version requests.
func (recipe Recipe) Validate() error { return recipe.validate() }

func literalValue(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, '\x00')
}

func (recipe Recipe) clone() Recipe {
	recipe.Tools = slices.Clone(recipe.Tools)
	recipe.Launch.Arguments = slices.Clone(recipe.Launch.Arguments)
	recipe.Launch.Environment = maps.Clone(recipe.Launch.Environment)

	return recipe
}

// Lock stores one resolved recipe without machine-local paths. Mise defines the
// lock contents and resolved versions. Callers save and load shared locks;
// encoding and decoding do not read or write files.
type Lock struct {
	FormatVersion  int             `json:"version"`
	RecipeRevision string          `json:"recipeRevision"`
	MiseVersion    string          `json:"miseVersion"`
	Platform       string          `json:"platform"`
	Recipe         Recipe          `json:"recipe"`
	NativeFiles    []mise.LockFile `json:"nativeFiles"`
}

func digest(content []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(content))
}

func (lock Lock) Validate() error {
	if lock.FormatVersion != 2 || lock.RecipeRevision != recipeRevision {
		return fmt.Errorf("unsupported lock format or recipe revision; resolve the installation again")
	}

	if err := lock.Recipe.validate(); err != nil {
		return err
	}

	return lock.miseLock().Validate()
}

// Keep mise's metadata in the existing outer JSON layout. Validation belongs to
// the integration so provisioning does not know native paths or version rules.
func (lock Lock) miseLock() mise.Lock {
	return mise.Lock{
		MiseVersion: lock.MiseVersion,
		Platform:    lock.Platform,
		NativeFiles: lock.NativeFiles,
	}
}

func (lock Lock) Encode() ([]byte, error) {
	if err := lock.Validate(); err != nil {
		return nil, err
	}

	return json.MarshalIndent(lock, "", "  ")
}

func DecodeLock(content []byte) (Lock, error) {
	var lock Lock

	if err := state.DecodeJSON(content, &lock); err != nil {
		return Lock{}, fmt.Errorf("decode installation lock: %w", err)
	}

	if err := lock.Validate(); err != nil {
		return Lock{}, err
	}

	return lock, nil
}

// Identity returns the SHA-256 of the encoded lock used for local installation
// storage and initialization matching. It reads and writes no files.
func (lock Lock) Identity() (string, error) {
	content, err := lock.Encode()
	if err != nil {
		return "", err
	}

	return digest(content), nil
}
