package provision

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/processenv"
	"github.com/dominikbraun/openlune/internal/state"
)

// Service installs tools in private storage supplied by the caller.
// Each installation's managed HOME lives beneath homeStorage, which must be
// outside the repository: tools that refuse to work in a directory containing
// HOME would otherwise reject the repository root.
// Both paths must be absolute, and their parent directories must be trusted.
// Install refuses to run beside another Install of the same installation;
// callers must otherwise run one operation at a time per storage directory.
//
// A failed installation leaves its files behind for inspection, and the next
// Install replaces them. An installation whose launch record is invalid stays
// until it is moved or removed. Construction reads and writes no files and
// makes no network requests.
type Service struct {
	storageDirectory string
	homeStorage      string
	client           *mise.Client
}

func NewService(storageDirectory, homeStorage string, client *mise.Client) (*Service, error) {
	if !filepath.IsAbs(storageDirectory) || !filepath.IsAbs(homeStorage) || client == nil {
		return nil, fmt.Errorf("provisioning requires absolute private storage, managed HOME storage and a mise client")
	}

	return &Service{
		storageDirectory: filepath.Clean(storageDirectory),
		homeStorage:      filepath.Clean(homeStorage),
		client:           client,
	}, nil
}

// RecordPath returns an installation’s local launch-record location without reading or
// writing files. Storage must use the same canonical path for install and launch.
func RecordPath(storageDirectory string, installation Installation) (string, error) {
	if !filepath.IsAbs(storageDirectory) || filepath.Clean(storageDirectory) != storageDirectory {
		return "", fmt.Errorf("launch storage must be an absolute clean path")
	}

	identity, err := installation.Identity()
	if err != nil {
		return "", err
	}

	return filepath.Join(storageDirectory, "installations", directoryName(identity), "launch.json"), nil
}

// directoryName names an installation's directory after its identity. Windows
// keeps the first 16 hexadecimal characters, 64 bits, because every character
// counts against its path limit for the package files nested below. Two
// installations sharing that prefix are not mixed up: the saved record holds
// the full inputs, including the checkout, and a mismatch fails as an
// installation requirements mismatch at that directory.
func directoryName(identity string) string {
	if runtime.GOOS == "windows" {
		return identity[:16]
	}

	return identity
}

// Install asks mise to install declared tools and saves a launch record.
// It returns the record's path. If the installation is already valid, it returns
// without acquiring or running mise or writing files. A failed installation
// leaves partial files and never publishes a launch record; the next Install
// removes that directory and installs again.
// Resolved holds the installation's EnvironmentFrom values. They are added to
// the literal install environment for mise install only and are never saved.
func (service *Service) Install(ctx context.Context, installation Installation, resolved map[string]string) (string, error) {
	if err := mise.CheckPlatform(); err != nil {
		return "", err
	}

	_, err := installation.Identity()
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

	recordPath, err := FindRecordPath(ctx, storageDirectory, installation, "")
	if err != nil {
		return "", err
	}

	directory := filepath.Dir(recordPath)

	usable, err := installed(ctx, recordPath, installation.Recipe.Launch)
	if err != nil {
		return "", err
	}
	if usable {
		return recordPath, nil
	}

	if err := privateDirectories(storageDirectory, "installations"); err != nil {
		return "", err
	}

	lock, err := lockInstallation(directory)
	if err != nil {
		return "", err
	}
	defer lock.Close()

	// Another apply may have finished this installation before the lock was free.
	usable, err = installed(ctx, recordPath, installation.Recipe.Launch)
	if err != nil {
		return "", err
	}
	if usable {
		return recordPath, nil
	}

	if err := os.RemoveAll(directory); err != nil {
		return "", installationRecoveryError(recordPath, fmt.Errorf("remove the unfinished installation: %w", err))
	}

	preparedClient, err := service.client.Acquire(ctx)
	if err != nil {
		return "", fmt.Errorf("acquire mise before installing %s: %w; retry openlune apply", directory, err)
	}

	// Each installation gets a fresh HOME, so installing again after a failure
	// also discards the state its tools left in HOME.
	if err := os.MkdirAll(service.homeStorage, 0700); err != nil {
		return "", fmt.Errorf("create managed HOME storage %s: %w", service.homeStorage, err)
	}

	home, err := os.MkdirTemp(service.homeStorage, "")
	if err != nil {
		return "", fmt.Errorf("create managed HOME in %s: %w", service.homeStorage, err)
	}

	if err := os.Mkdir(directory, 0700); err != nil {
		return "", fmt.Errorf("create installation %s: %w", directory, err)
	}

	environment := processenv.Values(installation.Recipe.Environment, resolved)
	discovered, err := preparedClient.Install(ctx, directory, home, installation.Recipe.Tools, environment, installation.Recipe.Launch.Command)
	if err != nil {
		return "", fmt.Errorf("%w; what it left in %s is kept for inspection until the next openlune apply, which installs again", redactResolved(err, resolved), directory)
	}

	record := launchRecord{
		FormatVersion:   5,
		Installation:    installation,
		Directory:       directory,
		Home:            home,
		Installations:   discovered.Installations,
		Requirements:    discovered.Requirements,
		Command:         discovered.Command,
		MiseEnvironment: discovered.Environment,
	}
	if _, err := record.appliedLaunch(); err != nil {
		return "", fmt.Errorf("validate installed launch: %w", err)
	}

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

// installed reports whether a usable installation exists. A missing directory
// and one without a launch record are both left to install.
func installed(ctx context.Context, recordPath string, launch LaunchSpec) (bool, error) {
	directory := filepath.Dir(recordPath)

	if _, err := os.Lstat(directory); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("inspect installation %s: %w", directory, err)
	}

	_, err := LoadLaunchSpec(ctx, recordPath, launch)
	if errors.Is(err, ErrInstallationUnfinished) {
		return false, nil
	}
	if err != nil {
		return false, installationRecoveryError(recordPath, err)
	}

	return true, nil
}

// redactResolved removes resolved install values from an install error, which
// can carry output from package code that echoes its environment. Literal
// install settings are already shown in review and stay visible.
func redactResolved(err error, resolved map[string]string) error {
	values := slices.DeleteFunc(slices.Collect(maps.Values(resolved)), func(value string) bool { return value == "" })
	if len(values) == 0 {
		return err
	}

	// Longer values first, so a value containing another is redacted whole.
	slices.SortFunc(values, func(first, second string) int { return len(second) - len(first) })
	replacements := make([]string, 0, 2*len(values))

	for _, value := range values {
		replacements = append(replacements, value, "[redacted]")
	}

	return errors.New(strings.NewReplacer(replacements...).Replace(err.Error()))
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
