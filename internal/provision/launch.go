package provision

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/state"
)

type appliedFile struct {
	Path   string      `json:"path"`
	Mode   fs.FileMode `json:"mode"`
	SHA256 string      `json:"sha256,omitempty"`
	Link   string      `json:"link,omitempty"`
}

// launchRecord saves a local installation and how to launch it. It cannot be
// shared as a portable lock or used to resolve dependencies. Files detect changes
// since installation; they do not prove the packages' origin. Callers must trust
// both the record and its private storage.
type launchRecord struct {
	FormatVersion   int                     `json:"version"`
	Lock            Lock                    `json:"lock"`
	Directory       string                  `json:"directory"`
	Installations   []mise.ToolInstallation `json:"installations"`
	Requirements    map[string]string       `json:"requirements"`
	Command         string                  `json:"command"`
	MiseEnvironment map[string]string       `json:"miseEnvironment"`
	Arguments       []string                `json:"arguments"`
	Environment     []string                `json:"environment"`
	Files           []appliedFile           `json:"files"`
}

// Launch describes a checked command and its arguments. Callers own the returned
// slices and choose how to attach input and output. Run checks the record again
// just before execution. This file never acquires mise or runs package managers.
type Launch struct {
	Command     string
	Arguments   []string
	Environment []string
}

// LoadLaunch reads a launch record and checks every installed file, including
// bundled dependencies and runtimes. Bytes, modes and symlink targets must match
// the saved inventory, with no missing or extra files. Symlinks must stay within
// recorded installations.
//
// It writes nothing and does not check network access or AI-client discovery.
// Callers must prevent changes to storage while it runs.
func LoadLaunch(ctx context.Context, recordPath string) (Launch, error) {
	launch, err := loadLaunch(ctx, recordPath)
	if err != nil {
		return Launch{}, fmt.Errorf("managed launch: %w; inspect the installation and run openlune apply once provisioning is connected", err)
	}

	return launch, nil
}

func loadLaunch(ctx context.Context, recordPath string) (Launch, error) {
	if err := mise.CheckPlatform(); err != nil {
		return Launch{}, err
	}

	if err := ctx.Err(); err != nil {
		return Launch{}, err
	}

	if !filepath.IsAbs(recordPath) || filepath.Clean(recordPath) != recordPath || filepath.Base(recordPath) != "launch.json" {
		return Launch{}, fmt.Errorf("an absolute applied launch.json path is required")
	}

	directory := filepath.Dir(recordPath)
	installations := filepath.Dir(directory)
	storage := filepath.Dir(installations)

	if filepath.Base(installations) != "installations" {
		return Launch{}, fmt.Errorf("launch record must belong to private installations storage")
	}

	for _, name := range []string{storage, installations, directory} {
		info, err := os.Lstat(name)
		if err != nil {
			return Launch{}, fmt.Errorf("inspect launch directory %s: %w", name, err)
		}

		if !info.IsDir() {
			return Launch{}, fmt.Errorf("launch directory %s must not be a symlink", name)
		}
	}

	workspace, err := state.OpenWorkspace(directory)
	if err != nil {
		return Launch{}, err
	}
	defer workspace.Close()

	observed, err := workspace.Read("launch.json")
	if err != nil {
		return Launch{}, err
	}

	if !observed.Exists {
		return Launch{}, fmt.Errorf("missing launch record (installation may be incomplete)")
	}

	var record launchRecord

	if err := state.DecodeJSON(observed.Content, &record); err != nil {
		return Launch{}, fmt.Errorf("decode launch record: %w", err)
	}

	identity, err := record.Lock.identity()
	if err != nil {
		return Launch{}, err
	}

	if record.FormatVersion != 3 || record.Directory != directory || filepath.Base(directory) != identity {
		return Launch{}, fmt.Errorf("launch record version, location or lock identity mismatch")
	}

	if err := mise.CheckEnvironment(directory, record.Lock.Recipe.Tools, record.Lock.miseLock()); err != nil {
		return Launch{}, err
	}

	launch, paths, err := record.appliedLaunch()
	if err != nil {
		return Launch{}, err
	}

	if !slices.Equal(record.Arguments, launch.Arguments) || !slices.Equal(record.Environment, launch.Environment) {
		return Launch{}, fmt.Errorf("applied command or environment does not match the locked recipe")
	}

	files, err := inventory(ctx, directory, paths...)
	if err != nil {
		return Launch{}, err
	}

	if !slices.Equal(files, record.Files) {
		return Launch{}, fmt.Errorf("installed file inventory changed or is incomplete")
	}

	return launch, nil
}

// Run launches the saved server in the supplied repository root with the supplied
// input and output. It waits for exit without initializing or supervising the server.
func Run(ctx context.Context, recordPath, repositoryRoot string, input io.Reader, output, errorOutput io.Writer) error {
	launch, err := LoadLaunch(ctx, recordPath)
	if err != nil {
		return err
	}

	if !filepath.IsAbs(repositoryRoot) {
		return fmt.Errorf("managed launch requires an absolute repository root")
	}

	command := exec.CommandContext(ctx, launch.Command, launch.Arguments...)
	command.Dir = repositoryRoot
	command.Env = launch.Environment
	command.Stdin = input
	command.Stdout = output
	command.Stderr = errorOutput

	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("run applied MCP server: %w", ctx.Err())
		}

		return fmt.Errorf("run applied MCP server: %w", err)
	}

	return nil
}

func inventory(ctx context.Context, directory string, installations ...string) ([]appliedFile, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	var files []appliedFile
	installationRoots := make([]string, 0, len(installations))
	seen := make(map[string]bool)

	for _, installation := range installations {
		resolvedRoot, err := filepath.EvalSymlinks(filepath.Join(directory, installation))
		if err != nil {
			return nil, fmt.Errorf("resolve installed directory %s: %w", installation, err)
		}

		installationRoots = append(installationRoots, resolvedRoot)
	}

	for _, installation := range installations {
		// WalkDir does not follow symlinks. Check parents separately so even an
		// entire installation redirected to another tree is rejected.
		components := strings.Split(installation, "/")

		for index := range components {
			name := strings.Join(components[:index+1], "/")
			info, err := root.Lstat(name)
			if err != nil {
				return nil, fmt.Errorf("inspect installed directory %s: %w", name, err)
			}

			if !info.IsDir() {
				return nil, fmt.Errorf("installed directory %s must not be a symlink", name)
			}
		}

		err = fs.WalkDir(root.FS(), installation, func(name string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}

			if seen[name] {
				return nil
			}

			seen[name] = true

			if err := ctx.Err(); err != nil {
				return err
			}

			info, err := entry.Info()
			if err != nil {
				return err
			}

			file := appliedFile{
				Path: name,
				Mode: info.Mode(),
			}

			switch {
			case info.IsDir():
			case info.Mode()&os.ModeSymlink != 0:
				file.Link, err = root.Readlink(name)
				if err != nil {
					return err
				}

				target, err := filepath.EvalSymlinks(filepath.Join(directory, name))
				if err != nil {
					return err
				}

				if !pathWithinAny(installationRoots, target) {
					return fmt.Errorf("installed symlink %s escapes the applied installations", name)
				}
			case info.Mode().IsRegular():
				reader, err := root.Open(name)
				if err != nil {
					return err
				}

				hash := sha256.New()
				_, copyErr := io.Copy(hash, reader)
				closeErr := reader.Close()
				if copyErr != nil {
					return copyErr
				}
				if closeErr != nil {
					return closeErr
				}

				file.SHA256 = fmt.Sprintf("%x", hash.Sum(nil))
			default:
				return fmt.Errorf("installed path %s is not a regular file, directory or confined symlink", name)
			}

			files = append(files, file)

			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("verify installed files in %s: %w", installation, err)
		}
	}

	slices.SortFunc(files, func(left, right appliedFile) int {
		return strings.Compare(left.Path, right.Path)
	})

	return files, ctx.Err()
}
