// Package application prepares reviewed MCP dependencies and initialization, then publishes
// configuration one file at a time. Returned publication errors trigger bounded
// rollback. Package effects remain, and there is no journal or crash recovery.
package application

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/credentialstore"
	"github.com/dominikbraun/openlune/internal/gitexclude"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/state"
)

// Confirmation reviews a plan. Approval also accepts its UnacceptedDeviations.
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
	// InitializerFinished reports each execution result so callers can discard successful logs.
	InitializerFinished func(error)
}

// ProvisioningProgress reports a tool installation before and after it runs.
// Callbacks run synchronously, outside confirmation. They must not change inputs
// or perform workflow operations. Completed counts successful operations in this
// stage. Total counts unique environments to install.
// Done marks the end of one operation. Err is set only on a failed completion.
type ProvisioningProgress struct {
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
	// undone after a publication error. Removed counts deleted files likewise.
	Changed              int
	Removed              int
	Installed            int
	Initialized          int
	InitializationReused int
	OwnershipChanged     bool
	// ExclusionsChanged reports that apply changed the repository's Git
	// exclude file to keep the generated files it does not commit out of Git.
	ExclusionsChanged bool
}

// Provisioner owns installation. Planning and launch never use it. Resolved
// holds the installation's envFrom values for this install only.
// PrepareCommand discovers a command within an existing managed installation;
// plan and verify read saved lookup data instead.
type Provisioner interface {
	Install(ctx context.Context, installation provision.Installation, resolved map[string]string) (string, error)
	PrepareCommand(ctx context.Context, recordPath, command string) error
}

type Service struct {
	Planner planning.Service
	// ProvisionerFor constructs repository-local provisioning only after review.
	ProvisionerFor func(repositoryRoot string) (Provisioner, error)
	// Secrets resolves install envFrom secret references; nil uses the OS store.
	Secrets credentialstore.Store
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
		return Result{}, fmt.Errorf("apply cancelled; nothing was changed")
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
	var constructed Provisioner

	// Provisioning is constructed once, when apply first installs or prepares.
	provisioner := func() (Provisioner, error) {
		if constructed != nil {
			return constructed, nil
		}

		if s.ProvisionerFor == nil {
			return nil, fmt.Errorf("MCP provisioning is not configured")
		}

		created, err := s.ProvisionerFor(req.RepositoryRoot)
		if err != nil {
			return nil, err
		}

		constructed = created

		return constructed, nil
	}

	for _, server := range current.MCP.Servers {
		if server.Recipe != nil && server.Status != mcp.Reuse {
			if _, err := provisioner(); err != nil {
				return result, err
			}

			break
		}
	}

	secrets := s.Secrets
	if secrets == nil {
		secrets = credentialstore.OS{}
	}

	installed := make(map[string]bool)
	installationTotal := 0

	for _, server := range current.MCP.Servers {
		if server.Recipe != nil && server.Status != mcp.Reuse && !installed[server.RecordPath] {
			installed[server.RecordPath] = true
			installationTotal++

			// Report unresolvable references before any installation runs. The
			// values are discarded and resolved again right before each install.
			if server.Installation != nil {
				if _, err := mcp.ResolveInstallEnvironment(server.ID, server.Installation.Recipe.EnvironmentFrom, secrets); err != nil {
					return result, fmt.Errorf("install MCP server %s environment: %w; no installations started; no client configuration was written", server.ID, err)
				}
			}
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

		progress := ProvisioningProgress{
			ServerID:  server.ID,
			Completed: result.Installed,
			Total:     installationTotal,
		}
		req.report(progress)

		resolved, err := mcp.ResolveInstallEnvironment(server.ID, server.Installation.Recipe.EnvironmentFrom, secrets)
		if err != nil {
			req.finish(progress, err)

			return result, fmt.Errorf("install MCP server %s environment: %w; completed installations are kept; no client configuration was written", server.ID, err)
		}

		recordPath, err := constructed.Install(ctx, *server.Installation, resolved)
		if err != nil {
			req.finish(progress, err)

			return result, fmt.Errorf("install MCP server %s: %w; completed preparation/installations are kept; no client configuration was written", server.ID, err)
		}

		if recordPath != server.RecordPath {
			err := fmt.Errorf("MCP server %s returned an unexpected launch record; no client configuration was written", server.ID)
			req.finish(progress, err)

			return result, err
		}

		req.finish(progress, nil)

		result.Installed++
		installed[server.RecordPath] = true
	}

	// Prepare each server command separately when several launches share tools.
	launchPrepared := false

	for _, server := range current.MCP.Servers {
		if server.Installation == nil || server.Launch == nil {
			continue
		}

		if _, err := provision.LoadLaunchSpec(server.RecordPath, *server.Launch); err == nil {
			continue
		} else if !errors.Is(err, provision.ErrCommandLookupMissing) {
			return result, err
		}

		preparer, err := provisioner()
		if err != nil {
			return result, err
		}

		if err := preparer.PrepareCommand(ctx, server.RecordPath, server.Launch.Command); err != nil {
			return result, fmt.Errorf("prepare MCP server %s launch: %w", server.ID, err)
		}

		launchPrepared = true
	}

	if result.Installed != 0 || launchPrepared {
		fresh, err := s.Planner.Plan(ctx, planRequest)
		if err != nil {
			return result, err
		}

		if !samePreparationInputs(current, fresh) {
			return result, fmt.Errorf("configuration changed during installation; installed dependencies are kept; run apply again")
		}

		current = fresh
	}

	current, err = s.initialize(ctx, req, planRequest, current, provisioner, &result)
	if err != nil {
		return result, err
	}

	result, err = publish(ctx, workspace, current, result)
	if err != nil {
		return result, err
	}

	// The exclude file follows the saved ownership and every successful apply
	// reconciles it, so a failure here is repaired by the next apply and
	// rolls nothing back.
	result.ExclusionsChanged, err = gitexclude.Update(ctx, req.RepositoryRoot, current.LocalOutputs())
	if err != nil {
		return result, fmt.Errorf("the setup was applied, but its generated files could not be kept out of Git: %w; run apply again once that is resolved", err)
	}

	return result, nil
}
