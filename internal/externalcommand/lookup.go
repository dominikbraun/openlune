// Package externalcommand selects and validates local executables without running them.
package externalcommand

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Lookup selects an executable regular file from the supplied PATH. Empty
// and relative PATH directories use the repository working directory. Explicit
// command paths bypass PATH. Same-drive relative command paths use the repository working
// directory. Other-drive relative Windows paths use that drive's native current
// directory. Links follow normal operating system rules. An unset or completely
// empty PATH searches no directories.
// The returned path is absolute; no files are written.
func Lookup(repositoryRoot, command, searchPath string) (string, error) {
	return LookupWithPathExt(repositoryRoot, command, searchPath, os.Getenv("PATHEXT"))
}

// LookupWithPathExt uses the supplied Windows executable extensions rather than
// the parent process environment. On other hosts pathExt is ignored.
func LookupWithPathExt(repositoryRoot, command, searchPath, pathExt string) (string, error) {
	if !filepath.IsAbs(repositoryRoot) {
		return "", fmt.Errorf("external command lookup requires an absolute repository root")
	}

	if filepath.IsAbs(command) || filepath.VolumeName(command) != "" || strings.ContainsRune(command, filepath.Separator) || (runtime.GOOS == "windows" && strings.ContainsRune(command, '/')) || command == "." || command == ".." {
		if !filepath.IsAbs(command) {
			var err error
			command, err = resolvePath(repositoryRoot, command)
			if err != nil {
				return "", err
			}
		}

		command = filepath.Clean(command)
		return selectExecutable(command, pathExt)
	}

	var prerequisiteError error

	for _, directory := range filepath.SplitList(searchPath) {
		if !filepath.IsAbs(directory) {
			var err error
			directory, err = resolvePath(repositoryRoot, directory)
			if err != nil {
				return "", fmt.Errorf("resolve PATH directory: %w", err)
			}
		}

		candidate := filepath.Join(directory, command)
		selected, err := selectExecutable(candidate, pathExt)
		if err != nil {
			if !os.IsNotExist(err) {
				prerequisiteError = err
			}

			continue
		}

		return selected, nil
	}

	if prerequisiteError != nil {
		return "", fmt.Errorf("command %q was not found executable in its effective PATH: %w", command, prerequisiteError)
	}

	return "", fmt.Errorf("command %q was not found in its effective PATH", command)
}

// Validate checks the file selected for execution, following normal symlink rules.
// Windows does not use Unix execute permission bits.
func Validate(command string) error {
	info, err := os.Stat(command)
	if err != nil {
		return fmt.Errorf("inspect executable %s: %w", command, err)
	}

	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0100 == 0) {
		if runtime.GOOS == "windows" {
			return fmt.Errorf("%s must be a regular executable file", command)
		}

		return fmt.Errorf("%s must be a regular owner-executable file", command)
	}

	return nil
}

func selectExecutable(path, pathExt string) (string, error) {
	if runtime.GOOS != "windows" {
		return path, Validate(path)
	}

	// As in Go's Windows LookPath, an existing explicit extension is tried first;
	// PATHEXT also permits names such as tool.cmd.exe.
	if filepath.Ext(path) != "" {
		if err := Validate(path); err == nil {
			return path, nil
		}
	}

	if pathExt == "" {
		pathExt = ".COM;.EXE;.BAT;.CMD"
	}

	var lastError error
	for extension := range strings.SplitSeq(pathExt, ";") {
		if extension == "" {
			continue
		}

		if !strings.HasPrefix(extension, ".") {
			extension = "." + extension
		}

		candidate := path + extension
		if err := Validate(candidate); err == nil {
			return candidate, nil
		} else {
			lastError = err
		}
	}

	if lastError != nil {
		return "", lastError
	}

	return "", fmt.Errorf("inspect executable %s: no executable extension in PATHEXT", path)
}

func resolvePath(repositoryRoot, path string) (string, error) {
	if runtime.GOOS == "windows" {
		if volume := filepath.VolumeName(path); volume != "" {
			if strings.EqualFold(volume, filepath.VolumeName(repositoryRoot)) {
				return filepath.Join(repositoryRoot, strings.TrimPrefix(path, volume)), nil
			}

			return filepath.Abs(path)
		}

		if len(path) > 0 && os.IsPathSeparator(path[0]) {
			return filepath.VolumeName(repositoryRoot) + path, nil
		}
	}

	return filepath.Join(repositoryRoot, path), nil
}
