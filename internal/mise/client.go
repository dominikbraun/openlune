// Package mise integrates OpenLune with its pinned, private mise executable.
// It downloads mise and uses its supported commands to resolve and install tools.
package mise

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

func runProcess(ctx context.Context, executable, directory string, arguments ...string) ([]byte, error) {
	if !filepath.IsAbs(executable) {
		return nil, fmt.Errorf("managed mise executable must be absolute")
	}

	command := exec.CommandContext(ctx, executable, arguments...)
	command.Dir = filepath.Join(directory, "managed")
	command.Env = controlledEnvironment(directory)
	output, err := command.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("mise %v: %w", arguments, ctx.Err())
		}

		return nil, fmt.Errorf("mise %v: %w: %s", arguments, err, output)
	}

	return output, nil
}

// Client resolves and installs tools through managed mise. It owns configuration,
// native lock files, command arguments and response decoding. Callers supply an
// absolute private directory with trusted parents and set context deadlines.
// Run one operation at a time per directory. Failed installs may leave files.
type Client struct {
	acquire func(context.Context) (string, error)
	run     func(context.Context, string, string, ...string) ([]byte, error)
}

// NewClient creates an integration without reading files or using the network.
// Pass Downloader.Ensure to acquire the verified executable. Acquisition happens
// only during explicit Resolve, Install or Which operations.
func NewClient(acquire func(context.Context) (string, error)) (*Client, error) {
	if acquire == nil {
		return nil, fmt.Errorf("mise requires a managed executable acquirer")
	}

	return &Client{
		acquire: acquire,
		run:     runProcess,
	}, nil
}

// Resolve asks mise to lock the tools in their declared order. It returns native
// lock files unchanged. It may acquire mise and contact registries, but does not
// install or run the requested tools. The caller owns temporary-directory cleanup.
func (client *Client) Resolve(ctx context.Context, directory string, tools []ToolRequirement) (Lock, error) {
	if err := CheckPlatform(); err != nil {
		return Lock{}, err
	}

	if err := ValidateTools(tools); err != nil {
		return Lock{}, err
	}

	if err := ctx.Err(); err != nil {
		return Lock{}, err
	}

	if err := prepareEnvironment(directory, tools, nil); err != nil {
		return Lock{}, err
	}

	executable, err := client.acquire(ctx)
	if err != nil {
		return Lock{}, err
	}

	if _, err := client.run(ctx, executable, directory, "lock", "--platform", lockPlatform); err != nil {
		return Lock{}, err
	}

	return readLock(directory)
}

// Install restores native locks, installs with --locked and discovers the command,
// installations and environment. Lock changes fail before discovery. It does not
// save an OpenLune launch record or audit installed file contents.
func (client *Client) Install(ctx context.Context, directory string, tools []ToolRequirement, lock Lock, command string) (Discovery, error) {
	if err := CheckPlatform(); err != nil {
		return Discovery{}, err
	}

	if err := ValidateTools(tools); err != nil {
		return Discovery{}, err
	}

	if err := lock.Validate(); err != nil {
		return Discovery{}, err
	}

	if !safeRelative(command) || strings.Contains(command, "/") {
		return Discovery{}, fmt.Errorf("launch command %q must name an installed executable", command)
	}

	if err := ctx.Err(); err != nil {
		return Discovery{}, err
	}

	if err := prepareEnvironment(directory, tools, lock.NativeFiles); err != nil {
		return Discovery{}, err
	}

	executable, err := client.acquire(ctx)
	if err != nil {
		return Discovery{}, err
	}

	if _, err := client.run(ctx, executable, directory, "install", "--locked"); err != nil {
		return Discovery{}, fmt.Errorf("install managed tools (partial files may remain in %s): %w", directory, err)
	}

	if err := checkNativeLocks(directory, lock); err != nil {
		return Discovery{}, err
	}

	discovered, err := client.discover(ctx, executable, directory, tools, command)
	if err != nil {
		return Discovery{}, err
	}

	if err := CheckEnvironment(directory, tools, lock); err != nil {
		return Discovery{}, err
	}

	return discovered, nil
}

// Which queries an already installed configuration for one command. It may
// acquire managed mise but does not install tools or execute the chosen command.
// Configuration and locks are checked before and after the query.
func (client *Client) Which(ctx context.Context, directory string, tools []ToolRequirement, lock Lock, command string) (string, error) {
	if err := CheckPlatform(); err != nil {
		return "", err
	}

	if !safeRelative(command) || strings.Contains(command, "/") {
		return "", fmt.Errorf("command must name an installed executable")
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	if err := CheckEnvironment(directory, tools, lock); err != nil {
		return "", err
	}

	executable, err := client.acquire(ctx)
	if err != nil {
		return "", err
	}

	output, err := client.run(ctx, executable, directory, "which", command)
	if err != nil {
		return "", fmt.Errorf("discover initializer executable: %w", err)
	}

	if err := CheckEnvironment(directory, tools, lock); err != nil {
		return "", err
	}

	return strings.TrimSpace(string(output)), nil
}
