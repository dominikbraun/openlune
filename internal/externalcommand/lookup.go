// Package externalcommand selects user-managed executables without running them.
package externalcommand

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Lookup selects a regular owner-executable file from the supplied PATH. Empty
// and relative PATH directories use the repository working directory. Explicit
// command paths bypass PATH. Relative command paths use the repository working
// directory. Links follow normal operating system rules. An unset or completely
// empty PATH searches no directories.
// The returned path is absolute; no files are written.
func Lookup(repositoryRoot, command, searchPath string) (string, error) {
	if !filepath.IsAbs(repositoryRoot) {
		return "", fmt.Errorf("external command lookup requires an absolute repository root")
	}

	if filepath.IsAbs(command) || strings.ContainsRune(command, filepath.Separator) || command == "." || command == ".." {
		if !filepath.IsAbs(command) {
			command = filepath.Join(repositoryRoot, command)
		}

		command = filepath.Clean(command)
		if err := executable(command); err != nil {
			return "", err
		}

		return command, nil
	}

	var prerequisiteError error

	for _, directory := range filepath.SplitList(searchPath) {
		if !filepath.IsAbs(directory) {
			directory = filepath.Join(repositoryRoot, directory)
		}

		candidate := filepath.Join(directory, command)
		if err := executable(candidate); err != nil {
			if !os.IsNotExist(err) {
				prerequisiteError = err
			}

			continue
		}

		return candidate, nil
	}

	if prerequisiteError != nil {
		return "", fmt.Errorf("command %q was not found executable in its effective PATH: %w", command, prerequisiteError)
	}

	return "", fmt.Errorf("command %q was not found in its effective PATH", command)
}

func executable(command string) error {
	info, err := os.Stat(command)
	if err != nil {
		return fmt.Errorf("inspect executable %s: %w", command, err)
	}

	if !info.Mode().IsRegular() || info.Mode().Perm()&0100 == 0 {
		return fmt.Errorf("%s must be a regular owner-executable file", command)
	}

	return nil
}
