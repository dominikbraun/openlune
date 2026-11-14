package mise

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/state"
)

func configuration(tools []ToolRequirement) string {
	var configuration strings.Builder
	configuration.WriteString("[tools]\n")

	for _, requirement := range tools {
		// JSON's string escapes are valid TOML basic-string escapes. This keeps
		// selectors literal, including punctuation, without guessing mise syntax.
		tool, _ := json.Marshal(requirement.Tool)
		version, _ := json.Marshal(requirement.VersionRequest)
		fmt.Fprintf(&configuration, "%s = %s\n", tool, version)
	}

	return configuration.String()
}

func prepareEnvironment(directory string, tools []ToolRequirement) error {
	if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory {
		return fmt.Errorf("mise environment directory must be absolute and clean")
	}

	if err := privateDirectories(directory, "home", "config", "system", "data", "cache", "state", "managed"); err != nil {
		return err
	}

	workspace, err := state.OpenWorkspace(directory)
	if err != nil {
		return err
	}
	defer workspace.Close()

	for name, content := range map[string][]byte{
		"empty.toml":                 nil,
		"managed/openlune.mise.toml": []byte(configuration(tools)),
	} {
		observed, err := workspace.Read(name)
		if err != nil {
			return err
		}

		if observed.Exists {
			if !bytes.Equal(observed.Content, content) {
				return fmt.Errorf("mise preparation file %s was edited; inspect and restore it before command discovery", filepath.Join(directory, name))
			}

			continue
		}

		if err := workspace.Replace(name, state.Snapshot{}, content, 0600); err != nil {
			return err
		}
	}

	return nil
}

// Give mise its own storage and configuration without inheriting the caller's
// environment. Launch later adds the checked values from mise and caller settings.
func controlledEnvironment(directory string) []string {
	return []string{
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin",
		"HOME=" + filepath.Join(directory, "home"),
		"MISE_CONFIG_DIR=" + filepath.Join(directory, "config"),
		"MISE_SYSTEM_CONFIG_DIR=" + filepath.Join(directory, "system"),
		"MISE_GLOBAL_CONFIG_FILE=" + filepath.Join(directory, "empty.toml"),
		"MISE_SYSTEM_CONFIG_FILE=" + filepath.Join(directory, "empty.toml"),
		"MISE_OVERRIDE_CONFIG_FILENAMES=openlune.mise.toml",
		"MISE_OVERRIDE_TOOL_VERSIONS_FILENAMES=none",
		"MISE_CEILING_PATHS=" + directory,
		"MISE_DATA_DIR=" + filepath.Join(directory, "data"),
		"MISE_CACHE_DIR=" + filepath.Join(directory, "cache"),
		"MISE_STATE_DIR=" + filepath.Join(directory, "state"),
		"MISE_TRUSTED_CONFIG_PATHS=" + filepath.Join(directory, "managed"),
		"MISE_AUTO_INSTALL=false",
		"MISE_YES=1",
	}
}

func safeRelative(name string) bool {
	return filepath.IsLocal(name) && name != "." && name == filepath.Clean(name) && !strings.ContainsAny(name, "\\:\x00")
}

func privateDirectories(directory string, names ...string) error {
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("create private storage %s: %w", directory, err)
	}

	info, err := os.Lstat(directory)
	if err != nil {
		return fmt.Errorf("inspect private storage %s: %w", directory, err)
	}

	if !info.IsDir() {
		return fmt.Errorf("private storage %s must be a directory, not a symlink", directory)
	}

	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer root.Close()

	for _, name := range names {
		if !safeRelative(name) || strings.Contains(name, "/") {
			return fmt.Errorf("invalid private directory %q", name)
		}

		if err := root.Mkdir(name, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}

		info, err := root.Lstat(name)
		if err != nil {
			return fmt.Errorf("inspect private directory %s: %w", name, err)
		}

		if !info.IsDir() {
			return fmt.Errorf("private directory %s must not be a symlink", name)
		}
	}

	return nil
}

// CheckEnvironment checks mise's saved configuration, and directories.
// It only reads files and never acquires or runs mise.
func CheckEnvironment(directory string, tools []ToolRequirement) error {
	if err := ValidateTools(tools); err != nil {
		return err
	}

	for _, name := range []string{"home", "config", "system", "data", "cache", "state", "managed"} {
		info, err := os.Lstat(filepath.Join(directory, name))
		if err != nil {
			return fmt.Errorf("inspect applied environment %s: %w", name, err)
		}

		if !info.IsDir() {
			return fmt.Errorf("applied environment %s must not be a symlink", name)
		}
	}

	workspace, err := state.OpenWorkspace(directory)
	if err != nil {
		return err
	}
	defer workspace.Close()

	for name, content := range map[string][]byte{
		"empty.toml":                 nil,
		"managed/openlune.mise.toml": []byte(configuration(tools)),
	} {
		if err := workspace.Check(name, state.Snapshot{
			Exists:  true,
			Content: content,
		}); err != nil {
			return fmt.Errorf("applied environment changed: %w", err)
		}
	}

	return nil
}

// validEnvironmentKey checks direct process environment entries, not shell names.
func validEnvironmentKey(key string) bool {
	return key != "" && literalValue(key) && !strings.ContainsRune(key, '=')
}

// ValidateEnvironment checks literal caller settings. The private HOME, PATH and
// MISE_* variables belong to the integration and cannot be overridden.
func ValidateEnvironment(values map[string]string) error {
	for key, value := range values {
		if !validEnvironmentKey(key) || key == "HOME" || key == "PATH" || strings.HasPrefix(key, "MISE_") {
			return fmt.Errorf("launch environment variable %q is invalid or reserved for the managed environment", key)
		}

		if !literalValue(value) {
			return fmt.Errorf("launch environment variable %s must be UTF-8 without NUL", key)
		}
	}

	return nil
}

// LaunchEnvironment combines the controlled base, mise's discovered changes and
// literal caller settings. It preserves PATH order and rejects changes to managed
// values. It does not check PATH directories or read or write files.
func LaunchEnvironment(directory string, discovered, overrides map[string]string) ([]string, error) {
	if err := ValidateEnvironment(overrides); err != nil {
		return nil, err
	}

	environment := make(map[string]string)

	for _, entry := range controlledEnvironment(directory) {
		key, value, _ := strings.Cut(entry, "=")
		environment[key] = value
	}

	for key, value := range discovered {
		if !validEnvironmentKey(key) || !literalValue(value) {
			return nil, fmt.Errorf("invalid discovered environment variable %q", key)
		}

		if key != "PATH" {
			if expected, controlled := environment[key]; controlled && value != expected {
				return nil, fmt.Errorf("discovered environment overrides managed %s", key)
			}
		}

		environment[key] = value
	}

	if _, ok := discovered["PATH"]; !ok {
		return nil, fmt.Errorf("mise discovery is missing PATH")
	}

	for key, value := range overrides {
		environment[key] = value
	}

	keys := make([]string, 0, len(environment))

	for key := range environment {
		keys = append(keys, key)
	}

	slices.Sort(keys)
	entries := make([]string, 0, len(keys))

	for _, key := range keys {
		entries = append(entries, key+"="+environment[key])
	}

	return entries, nil
}
