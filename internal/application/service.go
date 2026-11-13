// Package application prepares reviewed MCP dependencies and initialization, then publishes
// configuration one file at a time. Returned publication errors trigger bounded
// rollback. Package effects remain, and there is no journal or crash recovery.
package application

import (
	"context"
	"fmt"
	"io"
	"maps"
	"time"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/state"
)

type Confirmation func(context.Context, planning.Result) (bool, error)

type Request struct {
	RepositoryRoot          string
	ManifestPath            string
	Client                  client.ID
	Confirm                 Confirmation
	Progress                func(ProvisioningProgress)
	InitializationDecisions map[string]initialization.Decision
	InitializerOutput       io.Writer
	InitializerErrorOutput  io.Writer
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
	// Changed counts completed configuration writes, including writes later
	// undone after a publication error. It excludes the shared dependency lock.
	Changed              int
	Resolved             int
	Installed            int
	Initialized          int
	InitializationReused int
	OwnershipChanged     bool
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
		RepositoryRoot:          req.RepositoryRoot,
		ManifestPath:            req.ManifestPath,
		Client:                  req.Client,
		InitializationDecisions: req.InitializationDecisions,
	}
	reviewed, err := s.Planner.Plan(ctx, planRequest)
	if err != nil {
		return Result{}, err
	}

	if len(reviewed.Compilation.Skills) != 0 {
		return Result{}, fmt.Errorf("repository skill publication is not implemented; use plan to review rendered skills")
	}

	if err := checkInitializationDecisions(reviewed, req.InitializationDecisions); err != nil {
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

	needsInitializationReview := false
	for _, server := range current.MCP.Servers {
		if server.Initialization != nil && server.Initialization.Inputs == nil {
			needsInitializationReview = true
		}
	}

	if result.Installed != 0 {
		fresh, err := s.Planner.PlanWithLock(ctx, planRequest, current.MCP.NextLock)
		if err != nil {
			return result, err
		}

		if !samePreparationInputs(current, fresh) {
			return result, fmt.Errorf("configuration changed during installation; installed dependencies are kept; run apply again")
		}

		current = fresh
	}

	current, err = s.initialize(ctx, req, planRequest, current, provisioner, needsInitializationReview, &result)
	if err != nil {
		return result, err
	}

	return publish(ctx, workspace, current, result)
}
