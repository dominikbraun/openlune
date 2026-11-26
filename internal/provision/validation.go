package provision

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/externalcommand"
	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/processenv"
)

// installationRoots checks the saved installation roots without walking their
// contents. Returned paths are absolute and remain inside private storage.
func (record launchRecord) installationRoots() ([]string, error) {
	paths, err := mise.InstallationPaths(record.Installations, record.Requirements, record.Installation.Recipe.Tools)
	if err != nil {
		return nil, err
	}

	roots := make([]string, 0, len(paths))

	for _, name := range paths {
		// Check each reported root and its parents without walking installed files.
		components := strings.Split(name, "/")

		for index := range components {
			parent := filepath.Join(record.Directory, filepath.Join(components[:index+1]...))
			info, err := os.Lstat(parent)
			if err != nil {
				return nil, fmt.Errorf("inspect installation directory %s: %w", parent, err)
			}

			if !info.IsDir() {
				return nil, fmt.Errorf("installation directory %s must be a directory, not a symlink", parent)
			}
		}

		roots = append(roots, filepath.Join(record.Directory, name))
	}

	return roots, nil
}

// appliedLaunch checks saved paths and environment. Mise chooses runtimes;
// OpenLune does not guess interpreter names or inspect installed file contents.
func (record launchRecord) appliedLaunch() (Launch, error) {
	roots, err := record.installationRoots()
	if err != nil {
		return Launch{}, err
	}

	if err := installedExecutable(roots, record.Command); err != nil {
		return Launch{}, fmt.Errorf("applied MCP executable: %w", err)
	}

	launch, err := record.appliedSettings()
	if err != nil {
		return Launch{}, err
	}

	if err := validateRuntimeDirectories(record.Directory, launch.Environment); err != nil {
		return Launch{}, err
	}

	return launch, nil
}

// Windows profile and default scratch directories are runtime inputs, unlike
// mise's preparation files. Missing directories can be created by the tool;
// existing redirects must not silently change the private execution context.
func validateRuntimeDirectories(directory string, environment []string) error {
	if runtime.GOOS != "windows" {
		return nil
	}

	for _, entry := range environment {
		key, value, _ := strings.Cut(entry, "=")
		var name string

		switch processenv.Key(key) {
		case "APPDATA":
			name = "config"
		case "LOCALAPPDATA":
			name = "data"
		case "TEMP", "TMP":
			name = "cache"
		default:
			continue
		}

		expected := filepath.Join(directory, name)
		relative, err := filepath.Rel(expected, value)
		if err != nil || relative != "." {
			// Explicit scratch overrides are user choices, not private roots.
			continue
		}

		info, err := os.Lstat(expected)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("inspect launch %s directory %s: %w", key, expected, err)
		}

		if !info.IsDir() {
			return fmt.Errorf("launch %s directory %s must be a directory, not a symlink", key, expected)
		}
	}

	return nil
}

// appliedSettings checks environment requirements independently of command selection.
func (record launchRecord) appliedSettings() (Launch, error) {
	roots, err := record.installationRoots()
	if err != nil {
		return Launch{}, err
	}

	environment, err := mise.LaunchEnvironment(record.Directory, record.Home, record.MiseEnvironment, record.Installation.Recipe.Launch.Environment)
	if err != nil {
		return Launch{}, err
	}

	discoveredPath := processenv.Values(record.MiseEnvironment)["PATH"]
	if err := validateLaunchPath(discoveredPath, roots); err != nil {
		return Launch{}, err
	}

	return Launch{
		Command:     record.Command,
		Arguments:   slices.Clone(record.Installation.Recipe.Launch.Arguments),
		Environment: environment,
	}, nil
}

func installedExecutable(installations []string, executable string) error {
	if !filepath.IsAbs(executable) || filepath.Clean(executable) != executable {
		return fmt.Errorf("executable must be an absolute clean path: %q", executable)
	}

	if !pathWithinAny(installations, executable) {
		return fmt.Errorf("executable %s is outside selected installations", executable)
	}

	if err := externalcommand.Validate(executable); err != nil {
		return err
	}

	return nil
}

// pathWithin checks containment as written, without following symlinks.
func pathWithin(directory, name string) bool {
	relative, err := filepath.Rel(directory, name)

	return err == nil && (relative == "." || filepath.IsLocal(relative))
}

// throughVersionLink rewrites a path that enters an installation through a link
// beside it to the installation itself. Mise reports the installation directory
// for a tool but its version link, such as node/22 for node/22.23.5, for
// commands and PATH. Other paths are returned unchanged.
func throughVersionLink(directories []string, name string) string {
	for _, directory := range directories {
		parent := filepath.Dir(directory)

		relative, err := filepath.Rel(parent, name)
		if err != nil || !filepath.IsLocal(relative) {
			continue
		}

		link, rest, _ := strings.Cut(relative, string(filepath.Separator))

		target, err := filepath.EvalSymlinks(filepath.Join(parent, link))
		if err != nil {
			continue
		}

		resolvedDirectory, err := filepath.EvalSymlinks(directory)
		if err != nil {
			continue
		}

		if target == resolvedDirectory {
			return filepath.Join(directory, rest)
		}
	}

	return name
}

// pathWithinAny checks that the path and its resolved target each belong to a
// recorded installation. Links may connect different recorded roots, and a
// version link beside a root stands for that root.
func pathWithinAny(directories []string, name string) bool {
	resolvedName, err := filepath.EvalSymlinks(name)
	if err != nil {
		return false
	}

	name = throughVersionLink(directories, name)
	writtenWithin := false
	resolvedWithin := false

	for _, directory := range directories {
		resolvedDirectory, err := filepath.EvalSymlinks(directory)
		if err != nil {
			continue
		}

		writtenWithin = writtenWithin || pathWithin(directory, name)
		resolvedWithin = resolvedWithin || pathWithin(resolvedDirectory, resolvedName)
	}

	return writtenWithin && resolvedWithin
}

func validateLaunchPath(value string, installations []string) error {
	if value == "" {
		return fmt.Errorf("discovered PATH must not be empty")
	}

	for _, directory := range filepath.SplitList(value) {
		if !filepath.IsAbs(directory) || filepath.Clean(directory) != filepath.FromSlash(directory) {
			return fmt.Errorf("discovered PATH contains an empty, relative or unclean directory")
		}

		info, err := os.Stat(directory)
		if err != nil {
			return fmt.Errorf("inspect discovered PATH directory %s: %w", directory, err)
		}

		if !info.IsDir() {
			return fmt.Errorf("discovered PATH entry %s must be a directory", directory)
		}

		if !systemDirectory(directory) && !pathWithinAny(installations, directory) {
			return fmt.Errorf("discovered PATH directory %s is outside selected installations", directory)
		}
	}

	return nil
}

func systemDirectory(directory string) bool {
	for _, allowed := range mise.SystemDirectories() {
		relative, err := filepath.Rel(allowed, directory)
		if err == nil && relative == "." {
			return true
		}
	}

	return false
}
