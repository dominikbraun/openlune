// Package mise integrates OpenLune with its pinned, private mise executable.
// It downloads mise and uses its supported commands to install tools.
package mise

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/dominikbraun/openlune/internal/processenv"
)

// runProcess adds environment to the controlled base. Only installation passes
// one, so declared install settings reach package code but not discovery output.
func runProcess(ctx context.Context, executable, directory, home string, environment map[string]string, arguments ...string) ([]byte, error) {
	if !filepath.IsAbs(executable) {
		return nil, fmt.Errorf("managed mise executable must be absolute")
	}

	command := exec.CommandContext(ctx, executable, arguments...)
	command.Dir = filepath.Join(directory, "managed")
	command.Env = processenv.Merge(controlledEnvironment(directory, home), environment)
	output, err := command.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("mise %v: %w", arguments, ctx.Err())
		}

		return nil, fmt.Errorf("mise %v: %w: %s", arguments, err, output)
	}

	return output, nil
}

// Client installs tools through managed mise. It owns configuration, commands
// and response decoding. Callers supply an absolute private directory and a
// private HOME outside the repository, both with trusted parents, and set
// context deadlines.
// Run one operation at a time per directory. Failed installs may leave files.
type Client struct {
	acquire func(context.Context) (string, error)
	run     func(context.Context, string, string, string, map[string]string, ...string) ([]byte, error)
}

// NewClient creates an integration without reading files or using the network.
// Pass Downloader.Ensure to acquire the verified executable. Acquisition happens
// only during explicit Install or Which operations.
func NewClient(acquire func(context.Context) (string, error)) (*Client, error) {
	if acquire == nil {
		return nil, fmt.Errorf("mise requires a managed executable acquirer")
	}

	return &Client{
		acquire: acquire,
		run:     runProcess,
	}, nil
}

// Install installs declared tools and discovers the command, installations and
// environment. Environment holds the complete install-time settings; they are
// added to the controlled environment of mise install only. It does not save an
// OpenLune launch record or audit installed file contents.
func (client *Client) Install(ctx context.Context, directory, home string, tools []ToolRequirement, environment map[string]string, command string) (Discovery, error) {
	if err := CheckPlatform(); err != nil {
		return Discovery{}, err
	}

	if !filepath.IsAbs(directory) || filepath.Clean(directory) != directory {
		return Discovery{}, fmt.Errorf("mise environment directory must be absolute and clean")
	}

	if !filepath.IsAbs(home) || filepath.Clean(home) != home {
		return Discovery{}, fmt.Errorf("managed HOME %q must be an absolute clean path", home)
	}

	if err := ValidateTools(tools); err != nil {
		return Discovery{}, err
	}

	if err := ValidateEnvironment(environment); err != nil {
		return Discovery{}, fmt.Errorf("install %w", err)
	}

	if !safeRelative(command) || strings.ContainsAny(command, `/\`) {
		return Discovery{}, fmt.Errorf("launch command %q must name an installed executable", command)
	}

	if err := ctx.Err(); err != nil {
		return Discovery{}, err
	}

	executable, err := client.acquire(ctx)
	if err != nil {
		return Discovery{}, err
	}

	if err := prepareEnvironment(directory, home, tools); err != nil {
		return Discovery{}, err
	}

	if _, err := client.run(ctx, executable, directory, home, environment, "install"); err != nil {
		return Discovery{}, fmt.Errorf("install managed tools (partial files may remain in %s): %w", directory, err)
	}

	discovered, err := client.discover(ctx, executable, directory, home, tools, command)
	if err != nil {
		return Discovery{}, err
	}

	if err := CheckEnvironment(directory, tools); err != nil {
		return Discovery{}, err
	}

	return discovered, nil
}

// Which queries an already installed configuration for one command. It may
// acquire managed mise but does not install tools or execute the chosen command.
// Missing preparation files are restored. Existing edited files fail without
// replacement. Configuration is checked before and after the query.
func (client *Client) Which(ctx context.Context, directory, home string, tools []ToolRequirement, command string) (string, error) {
	if err := CheckPlatform(); err != nil {
		return "", err
	}

	if !safeRelative(command) || strings.ContainsAny(command, `/\`) {
		return "", fmt.Errorf("command must name an installed executable")
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	if err := prepareEnvironment(directory, home, tools); err != nil {
		return "", err
	}

	executable, err := client.acquire(ctx)
	if err != nil {
		return "", err
	}

	output, err := client.run(ctx, executable, directory, home, nil, "which", command)
	if err != nil {
		return "", fmt.Errorf("discover managed executable: %w", err)
	}

	if err := CheckEnvironment(directory, tools); err != nil {
		return "", err
	}

	name := strings.TrimSpace(string(output))
	if filepath.IsAbs(name) {
		name = filepath.Clean(name)
	}
	return name, nil
}

// Acquire obtains the verified package manager before creating installation state.
// The returned client uses that executable for this operation only.
func (client *Client) Acquire(ctx context.Context) (*Client, error) {
	executable, err := client.acquire(ctx)
	if err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return &Client{
		acquire: func(context.Context) (string, error) { return executable, nil },
		run:     client.run,
	}, nil
}
