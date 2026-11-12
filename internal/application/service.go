// Package application prepares reviewed MCP dependencies, then publishes
// configuration one file at a time. Failures keep completed package effects and
// writes. There is no journal or automatic rollback.
package application

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/state"
)

type Confirmation func(context.Context, planning.Result) (bool, error)

type Request struct {
	RepositoryRoot string
	ManifestPath   string
	Client         client.ID
	Confirm        Confirmation
	Progress       func(ProvisioningProgress)
}

type ProvisioningOperation string

const (
	ResolveOperation ProvisioningOperation = "resolve"
	InstallOperation ProvisioningOperation = "install"
)

// ProvisioningProgress reports a provisioning operation before it starts and
// after it ends.
// Callbacks run synchronously, outside confirmation. They must not change inputs
// or perform workflow operations. Completed counts successful operations in this
// stage. Total counts recipes for resolution and unique environments for install.
// Done marks the end of one operation. Err is set only on a failed completion.
type ProvisioningProgress struct {
	Operation ProvisioningOperation
	ServerID  string
	Completed int
	Total     int
	Done      bool
	Err       error
}

func (r Request) report(progress ProvisioningProgress) {
	if r.Progress != nil {
		r.Progress(progress)
	}
}

func (r Request) finish(progress ProvisioningProgress, err error) {
	progress.Done = true
	progress.Err = err

	if err == nil {
		progress.Completed++
	}

	r.report(progress)
}

type Result struct {
	Changed          int
	Resolved         int
	Installed        int
	OwnershipChanged bool
}

// Provisioner owns resolution and installation. Planning and launch never use it.
type Provisioner interface {
	Resolve(context.Context, provision.Recipe) (provision.Lock, error)
	Install(context.Context, provision.Lock) (string, error)
}

type Service struct {
	Planner planning.Service
	// ProvisionerFor constructs repository-local provisioning only after review.
	ProvisionerFor func(repositoryRoot string) (Provisioner, error)
}

func (s Service) Apply(ctx context.Context, req Request) (Result, error) {
	planRequest := planning.Request{
		RepositoryRoot: req.RepositoryRoot,
		ManifestPath:   req.ManifestPath,
		Client:         req.Client,
	}
	reviewed, err := s.Planner.Plan(ctx, planRequest)
	if err != nil {
		return Result{}, err
	}

	if req.Confirm == nil {
		return Result{}, fmt.Errorf("apply requires review and confirmation; noninteractive use requires --yes")
	}

	approved, err := req.Confirm(ctx, reviewed)
	if err != nil {
		return Result{}, err
	}

	if !approved {
		return Result{}, fmt.Errorf("apply cancelled; no native configuration changed")
	}

	workspace, err := state.OpenWorkspace(req.RepositoryRoot)
	if err != nil {
		return Result{}, err
	}
	defer workspace.Close()

	current, err := s.Planner.Plan(ctx, planRequest)
	if err != nil {
		return Result{}, err
	}

	if !planning.Equal(reviewed, current) {
		return Result{}, fmt.Errorf("configuration changed during review; run apply again")
	}

	result := Result{}
	var provisioner Provisioner

	for _, server := range current.MCP.Servers {
		if server.Recipe != nil && server.Status != mcp.Reuse {
			if s.ProvisionerFor == nil {
				return result, fmt.Errorf("MCP provisioning is not configured")
			}

			provisioner, err = s.ProvisionerFor(req.RepositoryRoot)
			if err != nil {
				return result, err
			}

			if provisioner == nil {
				return result, fmt.Errorf("MCP provisioning requires a non-nil service")
			}

			break
		}
	}

	resolved := mcp.Lock{
		Version: current.MCP.NextLock.Version,
		Servers: maps.Clone(current.MCP.NextLock.Servers),
	}
	unresolved := 0

	for _, server := range current.MCP.Servers {
		if server.Recipe != nil && server.Lock == nil {
			unresolved++
		}
	}

	for _, server := range current.MCP.Servers {
		if server.Recipe == nil || server.Lock != nil {
			continue
		}

		progress := ProvisioningProgress{
			Operation: ResolveOperation,
			ServerID:  server.ID,
			Completed: result.Resolved,
			Total:     unresolved,
		}
		req.report(progress)

		resolveContext, cancel := context.WithTimeout(ctx, 10*time.Minute)
		lock, err := provisioner.Resolve(resolveContext, *server.Recipe)
		cancel()
		if err != nil {
			req.finish(progress, err)

			return result, fmt.Errorf("resolve MCP server %s: %w; preparation may have downloaded mise or registry data; no native configuration published", server.ID, err)
		}

		req.finish(progress, nil)

		resolved.Servers[server.ID] = lock
		result.Resolved++
	}

	if result.Resolved != 0 {
		current, err = s.Planner.PlanWithLock(ctx, planRequest, resolved)
		if err != nil {
			return result, err
		}

		// The first review authorized preparation. Review the concrete native
		// locks separately before installing tools or publishing configuration.
		approved, err := req.Confirm(ctx, current)
		if err != nil {
			return result, err
		}

		if !approved {
			return result, fmt.Errorf("apply cancelled after dependency resolution; preparation is kept, no tools installed or native configuration published")
		}

		rechecked, err := s.Planner.PlanWithLock(ctx, planRequest, resolved)
		if err != nil {
			return result, err
		}

		if !planning.Equal(current, rechecked) {
			return result, fmt.Errorf("configuration changed during resolved review; run apply again")
		}
	}

	installed := make(map[string]bool)
	installationTotal := 0

	for _, server := range current.MCP.Servers {
		if server.Recipe != nil && server.Status != mcp.Reuse && !installed[server.RecordPath] {
			installed[server.RecordPath] = true
			installationTotal++
		}
	}

	clear(installed)

	for _, server := range current.MCP.Servers {
		if server.Recipe == nil || server.Status == mcp.Reuse {
			continue
		}

		if installed[server.RecordPath] {
			continue
		}

		if server.Lock == nil {
			return result, fmt.Errorf("MCP server %s is still unresolved; no configuration published", server.ID)
		}

		progress := ProvisioningProgress{
			Operation: InstallOperation,
			ServerID:  server.ID,
			Completed: result.Installed,
			Total:     installationTotal,
		}
		req.report(progress)

		installContext, cancel := context.WithTimeout(ctx, 10*time.Minute)
		recordPath, err := provisioner.Install(installContext, *server.Lock)
		cancel()
		if err != nil {
			req.finish(progress, err)

			return result, fmt.Errorf("install MCP server %s: %w; completed preparation/installations are kept; no native configuration published", server.ID, err)
		}

		if recordPath != server.RecordPath {
			err := fmt.Errorf("MCP server %s returned an unexpected launch record; no native configuration published", server.ID)
			req.finish(progress, err)

			return result, err
		}

		req.finish(progress, nil)

		result.Installed++
		installed[server.RecordPath] = true
	}

	if result.Installed != 0 {
		fresh, err := s.Planner.PlanWithLock(ctx, planRequest, current.MCP.NextLock)
		if err != nil {
			return result, err
		}

		// Successful installation changes only readiness, not reviewed inputs,
		// native output, lock bytes or ownership. Everything else must match.
		fresh.MCP.Servers = slices.Clone(fresh.MCP.Servers)

		for index := range fresh.MCP.Servers {
			if index < len(current.MCP.Servers) {
				fresh.MCP.Servers[index].Status = current.MCP.Servers[index].Status
			}
		}

		if !planning.Equal(current, fresh) {
			return result, fmt.Errorf("configuration changed during installation; installed dependencies are kept; run apply again")
		}
	}

	if len(current.MCP.LockContent) != 0 && !state.EqualSnapshot(current.MCP.BeforeLock, state.Snapshot{
		Exists:  true,
		Content: current.MCP.LockContent,
	}) {
		if err := ctx.Err(); err != nil {
			return result, err
		}

		if err := workspace.Replace(current.MCP.LockPath, current.MCP.BeforeLock, current.MCP.LockContent, 0644); err != nil {
			return result, fmt.Errorf("publish dependency lock: %w; installed dependencies are kept", err)
		}
	}

	if len(current.Changes) == 0 && !current.OwnershipChanged {
		return result, nil
	}

	content, err := json.MarshalIndent(current.NextOwnership, "", "  ")
	if err != nil {
		return result, fmt.Errorf("encode ownership: %w", err)
	}

	partial := func(err error) (Result, error) {
		return result, fmt.Errorf("apply stopped after %d configuration file write(s): %w; published locks and completed installations are kept; inspect and restore prior owned files or relocate newly created outputs before retrying; no automatic rollback", result.Changed, err)
	}

	for _, change := range current.Changes {
		if err := ctx.Err(); err != nil {
			return partial(err)
		}

		mode := os.FileMode(0644)
		if change.File.Path == mcp.LaunchPath {
			mode = 0600
		}

		if err := workspace.Replace(change.File.Path, change.Before, change.After.Content, mode); err != nil {
			return partial(err)
		}

		result.Changed++
	}

	// Ownership is committed last. Failure can leave outputs with old or missing
	// ownership, which the next plan treats as conflicts rather than adopting them.
	if err := ctx.Err(); err != nil {
		return partial(err)
	}

	if err := workspace.Replace(planning.OwnershipPath, current.Ownership, append(content, '\n'), 0600); err != nil {
		return partial(err)
	}

	result.OwnershipChanged = true

	return result, nil
}
