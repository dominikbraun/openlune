package provision

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/state"
)

// Service resolves and installs tools in private storage supplied by the caller.
// The storage path must be absolute, and its parent directories must be trusted.
// Callers must run one operation at a time per storage directory.
//
// Failed installations may leave files behind. Inspect and move or remove an
// incomplete or invalid installation before retrying. Construction reads and
// writes no files and makes no network requests.
type Service struct {
	storageDirectory string
	client           *mise.Client
}

func NewService(storageDirectory string, client *mise.Client) (*Service, error) {
	if !filepath.IsAbs(storageDirectory) || client == nil {
		return nil, fmt.Errorf("provisioning requires absolute private storage and a mise client")
	}

	return &Service{
		storageDirectory: filepath.Clean(storageDirectory),
		client:           client,
	}, nil
}

// RecordPath returns a lock's local launch-record location without reading or
// writing files. Storage must use the same canonical path for install and launch.
func RecordPath(storageDirectory string, lock Lock) (string, error) {
	if !filepath.IsAbs(storageDirectory) || filepath.Clean(storageDirectory) != storageDirectory {
		return "", fmt.Errorf("launch storage must be an absolute clean path")
	}

	identity, err := lock.Identity()
	if err != nil {
		return "", err
	}

	return filepath.Join(storageDirectory, "installations", identity, "launch.json"), nil
}

// Resolve asks mise to resolve the requested tools and returns its lock files
// unchanged, including any dependency lock files. It may download mise and contact
// registries, but does not install or run the requested tools.
func (service *Service) Resolve(ctx context.Context, recipe Recipe) (Lock, error) {
	if err := mise.CheckPlatform(); err != nil {
		return Lock{}, err
	}

	if err := recipe.validate(); err != nil {
		return Lock{}, err
	}

	if err := ctx.Err(); err != nil {
		return Lock{}, err
	}

	if err := privateDirectories(service.storageDirectory, "resolutions"); err != nil {
		return Lock{}, err
	}

	storageDirectory, err := filepath.EvalSymlinks(service.storageDirectory)
	if err != nil {
		return Lock{}, fmt.Errorf("resolve private storage path: %w", err)
	}

	directory, err := os.MkdirTemp(filepath.Join(storageDirectory, "resolutions"), "resolve-")
	if err != nil {
		return Lock{}, fmt.Errorf("create resolution directory: %w", err)
	}
	defer os.RemoveAll(directory)

	resolved, err := service.client.Resolve(ctx, directory, recipe.Tools)
	if err != nil {
		return Lock{}, err
	}

	lock := Lock{
		FormatVersion:  2,
		RecipeRevision: recipeRevision,
		MiseVersion:    resolved.MiseVersion,
		Platform:       resolved.Platform,
		Recipe:         recipe.clone(),
		NativeFiles:    resolved.NativeFiles,
	}

	if err := lock.Validate(); err != nil {
		return Lock{}, fmt.Errorf("resolved lock: %w", err)
	}

	return lock, nil
}

// Install asks mise to install the locked tools and saves a launch record.
// It returns the record's path. If the installation is already valid, it returns
// without acquiring or running mise or writing files. If mise changes a lock file
// during installation, Install fails without publishing a launch record.
func (service *Service) Install(ctx context.Context, lock Lock) (string, error) {
	if err := mise.CheckPlatform(); err != nil {
		return "", err
	}

	identity, err := lock.Identity()
	if err != nil {
		return "", err
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	if err := privateDirectories(service.storageDirectory); err != nil {
		return "", err
	}

	storageDirectory, err := filepath.EvalSymlinks(service.storageDirectory)
	if err != nil {
		return "", fmt.Errorf("resolve private storage path: %w", err)
	}

	directory := filepath.Join(storageDirectory, "installations", identity)
	recordPath := filepath.Join(directory, "launch.json")
	_, err = os.Lstat(directory)
	if err == nil {
		if _, err := LoadLaunch(ctx, recordPath); err != nil {
			return "", fmt.Errorf("reuse installation: %w", err)
		}

		return recordPath, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("inspect installation %s: %w", directory, err)
	}

	if err := privateDirectories(storageDirectory, "installations"); err != nil {
		return "", err
	}

	if err := os.Mkdir(directory, 0700); err != nil {
		return "", fmt.Errorf("create installation %s: %w", directory, err)
	}

	discovered, err := service.client.Install(ctx, directory, lock.Recipe.Tools, lock.miseLock(), lock.Recipe.Launch.Command)
	if err != nil {
		return "", err
	}

	record := launchRecord{
		FormatVersion:   4,
		Lock:            lock,
		Directory:       directory,
		Installations:   discovered.Installations,
		Requirements:    discovered.Requirements,
		Command:         discovered.Command,
		MiseEnvironment: discovered.Environment,
		Arguments:       slices.Clone(lock.Recipe.Launch.Arguments),
	}
	launch, err := record.appliedLaunch()
	if err != nil {
		return "", fmt.Errorf("validate installed launch: %w", err)
	}

	record.Environment = launch.Environment
	content, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return "", err
	}

	workspace, err := state.OpenWorkspace(directory)
	if err != nil {
		return "", err
	}
	defer workspace.Close()

	if err := ctx.Err(); err != nil {
		return "", err
	}

	if err := workspace.Replace("launch.json", state.Snapshot{}, content, 0600); err != nil {
		return "", err
	}

	return recordPath, nil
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
