package provision

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/processcommand"
	"github.com/dominikbraun/openlune/internal/state"
)

// launchRecord saves a local installation and how to launch it. It cannot be
// shared as a portable lock or used to resolve dependencies. Callers must trust
// the record, installed tools and private storage.
type launchRecord struct {
	FormatVersion   int                     `json:"version"`
	Installation    Installation            `json:"installation"`
	Directory       string                  `json:"directory"`
	Home            string                  `json:"home"`
	Installations   []mise.ToolInstallation `json:"installations"`
	Requirements    map[string]string       `json:"requirements"`
	Command         string                  `json:"command"`
	MiseEnvironment map[string]string       `json:"miseEnvironment"`
}

// Launch describes a checked command and its arguments. Callers own the returned
// slices and choose how to attach input and output. Loading never acquires mise
// or runs package managers.
type Launch struct {
	Command     string
	Arguments   []string
	Environment []string
}

// ErrInstallationUnfinished means an installation directory has no launch
// record: its installation failed or was interrupted, or the record was removed.
// Plan treats it as not installed and apply replaces the directory.
var ErrInstallationUnfinished = errors.New("the tool installation did not finish")

func loadRecord(ctx context.Context, recordPath string) (launchRecord, error) {
	if err := mise.CheckPlatform(); err != nil {
		return launchRecord{}, err
	}

	if err := ctx.Err(); err != nil {
		return launchRecord{}, err
	}

	if !filepath.IsAbs(recordPath) || filepath.Clean(recordPath) != recordPath || filepath.Base(recordPath) != "launch.json" {
		return launchRecord{}, fmt.Errorf("an absolute applied launch.json path is required")
	}

	directory := filepath.Dir(recordPath)
	installations := filepath.Dir(directory)
	storage := filepath.Dir(installations)

	if filepath.Base(installations) != "installations" {
		return launchRecord{}, fmt.Errorf("launch record must belong to private installations storage")
	}

	for _, name := range []string{storage, installations, directory} {
		info, err := os.Lstat(name)
		if err != nil {
			return launchRecord{}, fmt.Errorf("inspect launch directory %s: %w", name, err)
		}

		if !info.IsDir() {
			return launchRecord{}, fmt.Errorf("launch directory %s must not be a symlink", name)
		}
	}

	workspace, err := state.OpenWorkspace(directory)
	if err != nil {
		return launchRecord{}, err
	}
	defer workspace.Close()

	observed, err := workspace.Read("launch.json")
	if err != nil {
		return launchRecord{}, err
	}

	if !observed.Exists {
		return launchRecord{}, fmt.Errorf("%w: %s has no launch record; run openlune apply to install it again", ErrInstallationUnfinished, directory)
	}

	var record launchRecord

	if err := state.DecodeJSON(observed.Content, &record); err != nil {
		return launchRecord{}, fmt.Errorf("decode %s: %w", recordPath, err)
	}

	if record.FormatVersion != 5 {
		return launchRecord{}, fmt.Errorf("decode %s: unsupported launch record version %d", recordPath, record.FormatVersion)
	}

	identity, err := record.Installation.Identity()
	if err != nil {
		return launchRecord{}, fmt.Errorf("decode %s: %w", recordPath, err)
	}

	if record.Directory != directory || filepath.Base(directory) != directoryName(identity) {
		return launchRecord{}, fmt.Errorf("decode %s: launch record location or installation identity mismatch", recordPath)
	}

	// HOME is a runtime directory. Its absence or redirection changes private
	// managed execution, unlike disposable package-manager preparation files.
	if !filepath.IsAbs(record.Home) || filepath.Clean(record.Home) != record.Home {
		return launchRecord{}, fmt.Errorf("decode %s: launch HOME must be an absolute clean path", recordPath)
	}

	info, err := os.Lstat(record.Home)
	if err != nil {
		return launchRecord{}, fmt.Errorf("inspect launch HOME %s: %w", record.Home, err)
	}
	if !info.IsDir() {
		return launchRecord{}, fmt.Errorf("launch HOME %s must be a directory, not a symlink", record.Home)
	}

	_, err = record.appliedSettings()
	if err != nil {
		return launchRecord{}, err
	}

	return record, nil
}

// RunLaunch executes a previously checked launch with literal arguments and
// environment, forwarding received signals until it exits.
func RunLaunch(ctx context.Context, launch Launch, repositoryRoot string, input io.Reader, output, errorOutput io.Writer) error {
	if !filepath.IsAbs(repositoryRoot) {
		return fmt.Errorf("managed launch requires an absolute repository root")
	}

	command, err := processcommand.Command(repositoryRoot, launch.Command, launch.Arguments...)
	if err != nil {
		return fmt.Errorf("prepare managed command %s: %w", launch.Command, err)
	}

	command.Env = launch.Environment
	command.Stdin = input
	command.Stdout = output
	command.Stderr = errorOutput

	if err := processcommand.RunForwardingSignals(ctx, command); err != nil {
		return fmt.Errorf("run applied MCP server: %w", err)
	}

	return nil
}
