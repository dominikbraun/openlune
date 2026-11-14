package provision

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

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
	Installations   []mise.ToolInstallation `json:"installations"`
	Requirements    map[string]string       `json:"requirements"`
	Command         string                  `json:"command"`
	MiseEnvironment map[string]string       `json:"miseEnvironment"`

	// Earlier records duplicated settings derived from Installation and
	// MiseEnvironment. Read and check them when present, without requiring them.
	Arguments   []string `json:"arguments,omitempty"`
	Environment []string `json:"environment,omitempty"`
}

// Launch describes a checked command and its arguments. Callers own the returned
// slices and choose how to attach input and output. Run checks the record again
// just before execution. This file never acquires mise or runs package managers.
type Launch struct {
	Command     string
	Arguments   []string
	Environment []string
}

// LoadLaunch checks the saved installation, environment, installation roots and executable.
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
	record, err := loadRecord(ctx, recordPath)
	if err != nil {
		return Launch{}, err
	}

	return record.appliedLaunch()
}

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
		return launchRecord{}, fmt.Errorf("missing launch record (installation may be incomplete)")
	}

	if err := CheckRecordCompatibility(observed.Content, recordPath); err != nil {
		return launchRecord{}, err
	}

	var record launchRecord

	if err := state.DecodeJSON(observed.Content, &record); err != nil {
		return launchRecord{}, fmt.Errorf("decode launch record: %w", err)
	}

	identity, err := record.Installation.Identity()
	if err != nil {
		return launchRecord{}, err
	}

	if record.Directory != directory || filepath.Base(directory) != identity {
		return launchRecord{}, fmt.Errorf("launch record location or installation identity mismatch")
	}

	// HOME is a runtime directory. Its absence or redirection changes private
	// managed execution, unlike disposable package-manager preparation files.
	home := filepath.Join(directory, "home")
	info, err := os.Lstat(home)
	if err != nil {
		return launchRecord{}, fmt.Errorf("inspect launch HOME %s: %w", home, err)
	}
	if !info.IsDir() {
		return launchRecord{}, fmt.Errorf("launch HOME %s must be a directory, not a symlink", home)
	}

	launch, err := record.appliedSettings()
	if err != nil {
		return launchRecord{}, err
	}

	if (record.Arguments != nil && !slices.Equal(record.Arguments, launch.Arguments)) || (record.Environment != nil && !slices.Equal(record.Environment, launch.Environment)) {
		return launchRecord{}, fmt.Errorf("applied command or environment does not match the declared recipe")
	}

	return record, nil
}

// CheckRecordCompatibility identifies unsupported local launch formats without
// reading files. Callers use it on a previously applied binding before preparing
// its replacement, so legacy environments require explicit inspection and repair.
func CheckRecordCompatibility(content []byte, recordPath string) error {
	var header struct {
		Version int `json:"version"`
	}

	if err := json.Unmarshal(content, &header); err != nil {
		return fmt.Errorf("decode launch record: %w", err)
	}

	if header.Version != 5 {
		return fmt.Errorf("legacy or unsupported launch record at %s; inspect and move that installation directory aside before applying again; retain ownership and initialization attempts, then use explicit --rerun-init or --retry-init if requested", recordPath)
	}

	return nil
}

// Run launches the saved server in the supplied repository root with the supplied
// input and output. It waits for exit without initializing or supervising the server.
func Run(ctx context.Context, recordPath, repositoryRoot string, input io.Reader, output, errorOutput io.Writer) error {
	launch, err := LoadLaunch(ctx, recordPath)
	if err != nil {
		return err
	}

	return RunLaunch(ctx, launch, repositoryRoot, input, output, errorOutput)
}

// RunLaunch executes a previously checked launch with literal arguments and environment.
func RunLaunch(ctx context.Context, launch Launch, repositoryRoot string, input io.Reader, output, errorOutput io.Writer) error {
	if !filepath.IsAbs(repositoryRoot) {
		return fmt.Errorf("managed launch requires an absolute repository root")
	}

	command, err := processcommand.CommandContext(ctx, repositoryRoot, launch.Command, launch.Arguments...)
	if err != nil {
		return fmt.Errorf("prepare managed command %s: %w", launch.Command, err)
	}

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
