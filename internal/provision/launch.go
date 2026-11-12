package provision

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/state"
)

// launchRecord saves a local installation and how to launch it. It cannot be
// shared as a portable lock or used to resolve dependencies. Callers must trust
// the record, installed tools and private storage.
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
}

// Launch describes a checked command and its arguments. Callers own the returned
// slices and choose how to attach input and output. Run checks the record again
// just before execution. This file never acquires mise or runs package managers.
type Launch struct {
	Command     string
	Arguments   []string
	Environment []string
}

// LoadLaunch checks the saved lock, environment, installation roots and executable.
// It reads no installed file contents and does not detect dependency edits or
// missing files within an existing installation. It writes nothing and never
// acquires or runs mise. Callers must prevent changes to storage while it runs.
func LoadLaunch(ctx context.Context, recordPath string) (Launch, error) {
	launch, err := loadLaunch(ctx, recordPath)
	if err != nil {
		return Launch{}, fmt.Errorf("managed launch: %w; inspect the installation and run openlune apply", err)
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

	if record.FormatVersion != 4 || record.Directory != directory || filepath.Base(directory) != identity {
		return Launch{}, fmt.Errorf("launch record version, location or lock identity mismatch")
	}

	if err := mise.CheckEnvironment(directory, record.Lock.Recipe.Tools, record.Lock.miseLock()); err != nil {
		return Launch{}, err
	}

	launch, err := record.appliedLaunch()
	if err != nil {
		return Launch{}, err
	}

	if !slices.Equal(record.Arguments, launch.Arguments) || !slices.Equal(record.Environment, launch.Environment) {
		return Launch{}, fmt.Errorf("applied command or environment does not match the locked recipe")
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
