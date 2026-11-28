// Package verification inspects configuration without repairing or adopting it.
package verification

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/credentialstore"
	"github.com/dominikbraun/openlune/internal/externalcommand"
	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/processenv"
	"github.com/dominikbraun/openlune/internal/spec"
)

type Request struct {
	RepositoryRoot string
	ManifestPath   string
	Client         client.ID
}

// Finding states a problem relative to its Resource and Path. An empty
// Resource concerns OpenLune's local records rather than a declaration. An
// empty Path concerns no file. Client names the client whose setup has the
// problem; it is empty for MCP preparation all covered clients share.
type Finding struct {
	Client   client.ID
	Resource spec.Resource
	Path     string
	Message  string
	Remedy   Remedy
}

// Remedy names what resolves a finding.
type Remedy int

const (
	// Apply resolves the finding.
	Apply Remedy = iota
	// StoreCredential: storing the missing credential resolves the finding.
	StoreCredential
	// InstallCommand: installing the command where the client that starts the
	// MCP server finds it resolves the finding.
	InstallCommand
)

type Result struct {
	Findings []Finding
	// Notices name credentials whose presence verify cannot decide: a target
	// the launching client's environment may set, a store that did not answer,
	// or a variable a plain stdio entry reads that verify's environment lacks.
	Notices []Finding
	// Environment is the offline preview used for these checks.
	Environment planning.Result
}

type Service struct {
	Planner planning.Service
	// Secrets answers whether referenced credentials are stored; nil uses the OS store.
	Secrets credentialstore.Store
}

// Unapplied describes configuration whose planned action is still pending. A
// shared document reports one finding, so callers use this for the other
// resources that planning marks with an action.
func Unapplied(action string) string {
	switch action {
	case "update":
		return "differs from the manifest"
	case "remove":
		return "no longer declared"
	}

	return "not applied yet"
}

func (s Service) Verify(ctx context.Context, req Request) (Result, error) {
	plan, err := s.Planner.Plan(ctx, planning.Request{
		RepositoryRoot: req.RepositoryRoot,
		ManifestPath:   req.ManifestPath,
		Client:         req.Client,
	})
	if err != nil {
		return Result{}, err
	}

	result := Result{Environment: plan}
	covered := plan.Clients

	if covered == nil {
		covered = []planning.Result{plan}
	}

	for _, setup := range covered {
		for _, change := range setup.Changes {
			result.Findings = append(result.Findings, Finding{
				Client:   setup.Client,
				Resource: change.File.Resource,
				Path:     change.File.Path,
				Message:  Unapplied(change.Action),
			})
		}

		// An output another client still uses is kept, so no change names it.
		for _, removed := range setup.Removed {
			if len(removed.KeptFor) == 0 {
				continue
			}

			location := removed.Path
			if removed.NativeName != "" {
				location += " (" + removed.NativeName + ")"
			}

			result.Findings = append(result.Findings, Finding{
				Client:   setup.Client,
				Resource: removed.Resource,
				Path:     location,
				Message:  Unapplied("remove"),
			})
		}

	}

	// A record left to update is a finding only when nothing else in the run
	// is: a client releasing what a later one removes needs no own report.
	for _, setup := range covered {
		if len(result.Findings) == 0 && setup.OwnershipChanged && !setup.RecordOnly {
			result.Findings = append(result.Findings, Finding{
				Client:  setup.Client,
				Path:    planning.OwnershipPath,
				Message: "this client's setup is not recorded yet",
			})
		}
	}

	root, err := filepath.Abs(req.RepositoryRoot)
	if err != nil {
		return Result{}, err
	}

	for _, server := range plan.MCP.Servers {
		resource := spec.Resource{
			Kind: spec.MCPKind,
			ID:   server.ID,
		}

		// The client starts a plain entry's command itself, so it is found by
		// the rules external commands follow; only that client's environment
		// decides the variables, which is why they are notices.
		if server.Status == mcp.Plain {
			environment := processenv.Values(initialization.EnvironmentMap(os.Environ()), server.Launch.Environment)
			if _, err := externalcommand.Lookup(root, server.Launch.Command, environment["PATH"], environment["PATHEXT"]); err != nil {
				result.Findings = append(result.Findings, Finding{
					Resource: resource,
					Message:  err.Error(),
					Remedy:   InstallCommand,
				})
			}

			for _, variable := range server.Variables {
				if _, set := os.LookupEnv(variable); !set {
					result.Notices = append(result.Notices, Finding{
						Resource: resource,
						Message:  fmt.Sprintf("%q is not set here; set it in the environment the client is launched from", variable),
					})
				}
			}
		}

		if server.LaunchPending {
			result.Findings = append(result.Findings, Finding{
				Resource: resource,
				Path:     server.RecordPath,
				Message:  "launch command is not prepared yet",
			})
		}

		if initializer := server.Initialization; initializer != nil && (initializer.Inputs == nil || initializer.Requirement != initialization.Unchanged) {
			path, _ := initialization.AttemptPath(server.ID)
			message := "initializer has not run yet"

			switch {
			case initializer.Inputs == nil:
				message = "initializer is not prepared yet"
			case initializer.Requirement == initialization.RetryRequired:
				message = "initializer failed or was interrupted; run openlune apply --retry-init " + server.ID
			case initializer.Requirement == initialization.RerunRequired:
				message = "initializer inputs changed since it last succeeded; run openlune apply --rerun-init " + server.ID
			}

			result.Findings = append(result.Findings, Finding{
				Resource: resource,
				Path:     path,
				Message:  message,
			})
		}

		if server.Recipe != nil && server.Status != mcp.Reuse {
			result.Findings = append(result.Findings, Finding{
				Resource: resource,
				Path:     server.RecordPath,
				Message:  "declared tools are not installed",
			})
		}
	}

	for _, gap := range mcp.CredentialGaps(plan.MCP.Servers, s.Secrets) {
		finding := Finding{
			Resource: spec.Resource{
				Kind: spec.MCPKind,
				ID:   gap.ServerID,
			},
			// No path: the saved launch is correct and no file edit helps.
			Message: gap.Message(),
		}

		if gap.Missing() {
			finding.Remedy = StoreCredential
			result.Findings = append(result.Findings, finding)
		} else {
			result.Notices = append(result.Notices, finding)
		}
	}

	return result, nil
}
