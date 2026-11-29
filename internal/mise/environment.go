package mise

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/dominikbraun/openlune/internal/processenv"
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

func prepareEnvironment(directory, home string, tools []ToolRequirement) error {
	if runtime.GOOS == "windows" && windowsRoot() == "" {
		return fmt.Errorf("locate Windows system directory for managed environment")
	}

	if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory {
		return fmt.Errorf("mise environment directory must be absolute and clean")
	}

	if err := privateHome(home); err != nil {
		return err
	}

	if err := PrivateDirectories(directory, "config", "system", "data", "cache", "state", "managed"); err != nil {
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
// HOME lies outside the checkout because some tools refuse to work in a directory
// that contains HOME, and managed tools run from the repository root.
func controlledEnvironment(directory, home string) []string {
	environment := []string{
		"PATH=" + strings.Join(SystemDirectories(), string(os.PathListSeparator)),
		"HOME=" + home,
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

	if runtime.GOOS == "windows" {
		volume := filepath.VolumeName(home)
		environment = append(environment,
			"USERPROFILE="+home, "HOMEDRIVE="+volume, "HOMEPATH="+strings.TrimPrefix(home, volume),
			"APPDATA="+filepath.Join(directory, "config"), "LOCALAPPDATA="+filepath.Join(directory, "data"),
			"TEMP="+filepath.Join(directory, "cache"), "TMP="+filepath.Join(directory, "cache"),
			"SystemRoot="+windowsRoot(), "WINDIR="+windowsRoot(),
			"COMSPEC="+filepath.Join(windowsRoot(), "System32", "cmd.exe"),
			"PATHEXT=.COM;.EXE;.BAT;.CMD")
	}

	return environment
}

// SystemDirectories lists the operating system paths admitted to managed PATH.
// No contributor PATH or personal package-manager directory is inherited.
func SystemDirectories() []string {
	if runtime.GOOS == "windows" {
		root := windowsRoot()
		return []string{filepath.Join(root, "System32"), root, filepath.Join(root, "System32", "Wbem"), filepath.Join(root, "System32", "WindowsPowerShell", "v1.0")}
	}

	return []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"}
}

func safeRelative(name string) bool {
	return filepath.IsLocal(name) && name != "." && name == filepath.Clean(name) && !strings.ContainsAny(name, ":\x00")
}

func savedRelative(name string) bool {
	return name != "." && filepath.IsLocal(filepath.FromSlash(name)) && path.Clean(name) == name && !strings.ContainsAny(name, "\\:\x00")
}

// privateHome creates the managed HOME and its parents. The directory itself must
// not redirect managed execution through a symlink.
func privateHome(home string) error {
	if !filepath.IsAbs(home) || filepath.Clean(home) != home {
		return fmt.Errorf("managed HOME %q must be an absolute clean path", home)
	}

	if err := os.MkdirAll(home, 0700); err != nil {
		return fmt.Errorf("create managed HOME %s: %w", home, err)
	}

	info, err := os.Lstat(home)
	if err != nil {
		return fmt.Errorf("inspect managed HOME %s: %w", home, err)
	}

	if !info.IsDir() {
		return fmt.Errorf("managed HOME %s must be a directory, not a symlink", home)
	}

	if runtime.GOOS == "windows" {
		// Windows resolves a profile's application-data folders from USERPROFILE
		// and reports none while they are missing. mise's attestation verifier
		// keeps its trust root there and cannot verify without one.
		for _, name := range []string{"Local", "Roaming"} {
			directory := filepath.Join(home, "AppData", name)
			if err := os.MkdirAll(directory, 0700); err != nil {
				return fmt.Errorf("create managed HOME folder %s: %w", directory, err)
			}
		}
	}

	return nil
}

// PrivateDirectories creates directory and its named children with private
// permissions where missing, and rejects any of them that is a symlink.
func PrivateDirectories(directory string, names ...string) error {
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
		if !safeRelative(name) || strings.ContainsAny(name, `/\`) {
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

	for _, name := range []string{"config", "system", "data", "cache", "state", "managed"} {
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
// MISE_* variables belong to the integration and cannot be overridden. Windows
// home/configuration aliases and the system root have the same boundary.
func ValidateEnvironment(values map[string]string) error {
	if err := processenv.ValidateAliases(values); err != nil {
		return err
	}

	for key, value := range values {
		if !validEnvironmentKey(key) || reservedEnvironmentKey(key) {
			return fmt.Errorf("environment variable %q is invalid or reserved for the managed environment", key)
		}

		if !literalValue(value) {
			return fmt.Errorf("environment variable %s must be UTF-8 without NUL", key)
		}
	}

	return nil
}

func reservedEnvironmentKey(key string) bool {
	key = processenv.Key(key)
	if key == "HOME" || key == "PATH" || strings.HasPrefix(key, "MISE_") {
		return true
	}

	if runtime.GOOS == "windows" {
		switch key {
		case "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "APPDATA", "LOCALAPPDATA", "SYSTEMROOT", "WINDIR":
			return true
		}
	}

	return false
}

// LaunchEnvironment combines the controlled base, mise's discovered changes and
// literal caller settings. It preserves PATH order and rejects changes to managed
// values. It does not check PATH directories or read or write files.
func LaunchEnvironment(directory, home string, discovered, overrides map[string]string) ([]string, error) {
	if runtime.GOOS == "windows" && windowsRoot() == "" {
		return nil, fmt.Errorf("locate Windows system directory for managed launch")
	}

	if err := ValidateEnvironment(overrides); err != nil {
		return nil, fmt.Errorf("launch %w", err)
	}

	if err := processenv.ValidateAliases(discovered); err != nil {
		return nil, fmt.Errorf("mise discovery: %w", err)
	}

	environment := make(map[string]string)

	for _, entry := range controlledEnvironment(directory, home) {
		key, value, _ := strings.Cut(entry, "=")
		environment[processenv.Key(key)] = value
	}

	// Check the discovered spelling: Windows key folding replaces invalid UTF-8.
	for key, value := range discovered {
		if !validEnvironmentKey(key) || !literalValue(value) {
			return nil, fmt.Errorf("invalid discovered environment variable %q", key)
		}
	}

	for key, value := range processenv.Values(discovered) {
		if key != "PATH" && reservedEnvironmentKey(key) {
			if expected, controlled := environment[key]; controlled && !equivalentControlledValue(key, expected, value) {
				return nil, fmt.Errorf("discovered environment overrides managed %s", key)
			}
		}

		environment[processenv.Key(key)] = value
	}

	if _, ok := processenv.Values(discovered)["PATH"]; !ok {
		return nil, fmt.Errorf("mise discovery is missing PATH")
	}

	for key, value := range processenv.Values(overrides) {
		environment[processenv.Key(key)] = value
	}

	return processenv.Merge(nil, environment), nil
}

// Windows directory aliases retain the same private environment boundary.
// Non-path settings and all Unix values keep literal comparison semantics.
func equivalentControlledValue(key, expected, value string) bool {
	if expected == value {
		return true
	}

	if runtime.GOOS != "windows" {
		return false
	}

	if filepath.IsAbs(expected) && filepath.IsAbs(value) {
		relative, err := filepath.Rel(expected, value)

		return err == nil && relative == "."
	}

	switch key {
	case "HOMEDRIVE":
		return strings.EqualFold(expected, value)
	case "HOMEPATH":
		return filepath.VolumeName(value) == "" && strings.EqualFold(filepath.Clean(expected), filepath.Clean(value))
	}

	return false
}
