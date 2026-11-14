package provision

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/mise"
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

	return record.appliedSettings()
}

// appliedSettings checks environment requirements independently of command selection.
func (record launchRecord) appliedSettings() (Launch, error) {
	roots, err := record.installationRoots()
	if err != nil {
		return Launch{}, err
	}

	environment, err := mise.LaunchEnvironment(record.Directory, record.MiseEnvironment, record.Installation.Recipe.Launch.Environment)
	if err != nil {
		return Launch{}, err
	}

	discoveredPath := record.MiseEnvironment["PATH"]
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

	info, err := os.Stat(executable)
	if err != nil {
		return fmt.Errorf("inspect %s: %w", executable, err)
	}

	if !pathWithinAny(installations, executable) {
		return fmt.Errorf("executable %s is outside selected installations", executable)
	}

	if !info.Mode().IsRegular() || info.Mode().Perm()&0100 == 0 {
		return fmt.Errorf("executable %s must be regular and owner-executable", executable)
	}

	return nil
}

// pathWithin checks containment as written, without following symlinks.
func pathWithin(directory, name string) bool {
	relative, err := filepath.Rel(directory, name)

	return err == nil && (relative == "." || safeRelative(relative))
}

// pathWithinAny checks that the path and its resolved target each belong to a
// recorded installation. Links may connect different recorded roots.
func pathWithinAny(directories []string, name string) bool {
	resolvedName, err := filepath.EvalSymlinks(name)
	if err != nil {
		return false
	}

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
		if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory {
			return fmt.Errorf("discovered PATH contains an empty, relative or unclean directory")
		}

		info, err := os.Stat(directory)
		if err != nil {
			return fmt.Errorf("inspect discovered PATH directory %s: %w", directory, err)
		}

		if !info.IsDir() {
			return fmt.Errorf("discovered PATH entry %s must be a directory", directory)
		}

		if !slices.Contains([]string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"}, directory) && !pathWithinAny(installations, directory) {
			return fmt.Errorf("discovered PATH directory %s is outside selected installations", directory)
		}
	}

	return nil
}
