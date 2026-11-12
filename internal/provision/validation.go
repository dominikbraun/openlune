package provision

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/dominikbraun/openlune/internal/mise"
)

// appliedLaunch checks the saved paths and environment. Mise chooses runtimes;
// OpenLune does not guess interpreter names or inspect their commands. The file
// inventory is checked separately using the returned installation paths.
func (record launchRecord) appliedLaunch() (Launch, []string, error) {
	paths, err := mise.InstallationPaths(record.Installations, record.Requirements, record.Lock.Recipe.Tools)
	if err != nil {
		return Launch{}, nil, err
	}

	roots := make([]string, 0, len(paths))

	for _, name := range paths {
		roots = append(roots, filepath.Join(record.Directory, name))
	}

	if err := installedExecutable(roots, record.Command); err != nil {
		return Launch{}, nil, fmt.Errorf("applied MCP executable: %w", err)
	}

	environment, err := mise.LaunchEnvironment(record.Directory, record.MiseEnvironment, record.Lock.Recipe.Launch.Environment)
	if err != nil {
		return Launch{}, nil, err
	}

	discoveredPath := record.MiseEnvironment["PATH"]
	if err := validateLaunchPath(discoveredPath, roots); err != nil {
		return Launch{}, nil, err
	}

	return Launch{
		Command:     record.Command,
		Arguments:   slices.Clone(record.Lock.Recipe.Launch.Arguments),
		Environment: environment,
	}, paths, nil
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
