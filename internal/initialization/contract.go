// Package initialization executes reviewed initializer commands and saves local
// attempts. Input matching and encoding read and write no files. Planning reads
// saved attempts and external prerequisites without executing commands.
package initialization

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/processenv"
)

// Declaration describes one direct command, without shell or variable expansion.
// Arguments retain their order and empty strings. Omitted and empty argument
// lists or environment maps have the same meaning. No server arguments are inherited.
type Declaration struct {
	Command     string            `json:"command" yaml:"command"`
	Arguments   []string          `json:"args,omitempty" yaml:"args"`
	Environment map[string]string `json:"env,omitempty" yaml:"env"`
}

// Validate checks literal settings without looking up or executing the command.
// Managed commands must name an installed executable and cannot override the
// environment variables reserved by mise. External commands may use absolute
// or project-relative paths.
func (declaration Declaration) Validate(managed bool) error {
	command := declaration.Command
	if !literal(command) || strings.TrimSpace(command) == "" {
		return fmt.Errorf("initialize.command must be nonblank UTF-8 without NUL")
	}

	if managed {
		if command == "." || command == ".." || strings.ContainsAny(command, "/\\:") {
			return fmt.Errorf("initialize.command must name an executable installed by mise")
		}
	}

	for _, argument := range declaration.Arguments {
		if !literal(argument) {
			return fmt.Errorf("initialize.args must contain UTF-8 strings without NUL")
		}
	}

	if err := validateEnvironment(declaration.Environment, false); err != nil {
		return fmt.Errorf("initialize.env: %w", err)
	}

	if managed {
		if err := mise.ValidateEnvironment(declaration.Environment); err != nil {
			return fmt.Errorf("initialize.env: %w", err)
		}
	}

	return nil
}

// Inputs contains the complete reviewed execution context. Executable is the
// selected absolute path. Environment includes all effective values, including
// inherited external values. ServerEnvironment preserves declared overrides.
// InstallationID identifies the actual saved managed environment and is empty for
// external commands. RepositoryRoot is the canonical execution directory.
//
// Digest uses declared external configuration rather than inherited values for
// persisted reuse. Review rechecks must compare complete Inputs separately.
// Callers supply checked dependency results and prevent concurrent changes.
// These checks validate data, not executable files or installation contents.
// Inputs keeps caller-owned slices and maps; do not change them during a call.
type Inputs struct {
	ServerID          string            `json:"serverID"`
	RepositoryRoot    string            `json:"repositoryRoot"`
	Declaration       Declaration       `json:"initialize"`
	Executable        string            `json:"executable"`
	Environment       map[string]string `json:"environment,omitempty"`
	ServerEnvironment map[string]string `json:"serverEnvironment,omitempty"`
	InstallationID    string            `json:"installationID,omitempty"`

	// PreviousInputs contains reconstructed saved declarations for legacy matching.
	// It is not encoded. Assess checks equivalent current inputs and the historical
	// digest before using it as evidence for reuse.
	PreviousInputs *Inputs `json:"-"`
}

func (inputs Inputs) Validate() error {
	if !validServerID(inputs.ServerID) {
		return fmt.Errorf("invalid initialization server ID %q", inputs.ServerID)
	}

	if !literal(inputs.RepositoryRoot) || !filepath.IsAbs(inputs.RepositoryRoot) || filepath.Clean(inputs.RepositoryRoot) != inputs.RepositoryRoot {
		return fmt.Errorf("MCP server %s initialization requires an absolute clean repository root", inputs.ServerID)
	}

	if inputs.InstallationID != "" && !validDigest(inputs.InstallationID) {
		return fmt.Errorf("MCP server %s initialization requires a SHA-256 installation identity", inputs.ServerID)
	}

	if err := inputs.Declaration.Validate(inputs.InstallationID != ""); err != nil {
		return fmt.Errorf("MCP server %s: %w", inputs.ServerID, err)
	}

	if !literal(inputs.Executable) || !filepath.IsAbs(inputs.Executable) || filepath.Clean(inputs.Executable) != inputs.Executable {
		return fmt.Errorf("MCP server %s initializer executable must be an absolute clean path", inputs.ServerID)
	}

	if err := validateEnvironment(inputs.Environment, true); err != nil {
		return fmt.Errorf("MCP server %s initializer environment: %w", inputs.ServerID, err)
	}

	if err := validateEnvironment(inputs.ServerEnvironment, false); err != nil {
		return fmt.Errorf("MCP server %s initializer server environment: %w", inputs.ServerID, err)
	}

	return nil
}

// Digest hashes version-3 reuse inputs deterministically. External inherited
// environment values and shadowed declared overrides are excluded. Effective
// overrides, the selected executable and managed environment remain significant.
// The complete environment still belongs to Inputs for execution and review
// consistency.
func (inputs Inputs) Digest() (string, error) {
	if err := inputs.Validate(); err != nil {
		return "", err
	}

	if inputs.InstallationID == "" {
		inputs.Environment = nil
	}

	inputs.ServerEnvironment = processenv.Values(inputs.ServerEnvironment, inputs.Declaration.Environment)
	if inputs.Environment != nil {
		inputs.Environment = processenv.Values(inputs.Environment)
	}
	inputs.Declaration.Environment = nil

	return inputs.digest(3)
}

func (inputs Inputs) versionTwoDigest() (string, error) {
	if inputs.InstallationID == "" {
		inputs.Environment = nil
	}

	return inputs.digest(2)
}

// legacyDigest reproduces the original identity for conservative version-1 reuse.
func (inputs Inputs) legacyDigest() (string, error) {
	inputs.ServerEnvironment = nil

	return inputs.digest(1)
}

func (inputs Inputs) digest(version int) (string, error) {
	content, err := json.Marshal(struct {
		Version int    `json:"version"`
		Inputs  Inputs `json:"inputs"`
	}{
		Version: version,
		Inputs:  inputs,
	})
	if err != nil {
		return "", fmt.Errorf("encode initialization inputs: %w", err)
	}

	return fmt.Sprintf("%x", sha256.Sum256(content)), nil
}

var serverIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)
var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

func validServerID(value string) bool {
	return len(value) <= 64 && serverIDPattern.MatchString(value)
}

func validDigest(value string) bool { return digestPattern.MatchString(value) }

func literal(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, 0)
}

func validateEnvironment(values map[string]string, inherited bool) error {
	if err := processenv.ValidateAliases(values); err != nil {
		return err
	}

	for name, value := range values {
		// Windows carries per-drive working directories as inherited =C: keys.
		driveDirectory := inherited && runtime.GOOS == "windows" && len(name) == 3 && name[0] == '=' && name[2] == ':' && ((name[1] >= 'A' && name[1] <= 'Z') || (name[1] >= 'a' && name[1] <= 'z'))
		if name == "" || (strings.ContainsRune(name, '=') && !driveDirectory) || !literal(name) || !literal(value) {
			return fmt.Errorf("expected nonempty variable names without = or NUL and UTF-8 values without NUL")
		}
	}

	return nil
}
