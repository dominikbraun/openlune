package application

import (
	"context"
	"fmt"
	"slices"

	"github.com/dominikbraun/openlune/internal/initialization"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/provision"
	"github.com/dominikbraun/openlune/internal/state"
)

// CommandPreparer discovers a command within an existing managed installation.
// Only apply uses it. Plan and verify read saved lookup data instead.
type CommandPreparer interface {
	PrepareCommand(context.Context, provision.Lock, string) error
}

func checkInitializationDecisions(plan planning.Result, decisions map[string]initialization.Decision) error {
	declared := make(map[string]bool)

	for _, server := range plan.MCP.Servers {
		initializer := server.Initialization
		if initializer == nil {
			continue
		}

		declared[server.ID] = true
		if initializer.Inputs == nil && initializer.Requirement == "" {
			continue
		}

		if _, err := initializer.Requirement.Authorize(decisions[server.ID]); err != nil {
			if initializer.Requirement == initialization.RerunRequired && initializer.Before.Exists {
				previous, decodeError := initialization.DecodeAttempt(initializer.Before.Content)
				if decodeError == nil && previous.FormatVersion == 1 {
					return fmt.Errorf("MCP server %s legacy initialization success no longer matches its complete original inputs; its saved digest cannot prove reuse after inherited environment changes: %w", server.ID, err)
				}
			}

			return fmt.Errorf("MCP server %s: %w", server.ID, err)
		}
	}

	for id, decision := range decisions {
		if !declared[id] || decision != initialization.Retry && decision != initialization.Rerun {
			return fmt.Errorf("invalid initialization decision %q for server %q; use a declared server with initialize", decision, id)
		}
	}

	return nil
}

// samePreparationInputs allows only installation readiness and newly discovered
// initializer inputs to change. Declarations, attempts and configuration must
// still match the reviewed plan. Concrete inputs receive another review.
func samePreparationInputs(before, after planning.Result) bool {
	after.MCP.Servers = slices.Clone(after.MCP.Servers)

	for index := range after.MCP.Servers {
		if index >= len(before.MCP.Servers) {
			break
		}

		server := &after.MCP.Servers[index]
		previous := before.MCP.Servers[index]
		server.Status = previous.Status
		if server.Initialization != nil && previous.Initialization != nil && previous.Initialization.Inputs == nil {
			initializer := *server.Initialization
			initializer.Inputs = nil
			initializer.Requirement = previous.Initialization.Requirement
			server.Initialization = &initializer
		}
	}

	return planning.Equal(before, after)
}

func (s Service) initialize(ctx context.Context, req Request, planRequest planning.Request, current planning.Result, provisioner Provisioner, needsReview bool, result *Result) (planning.Result, error) {
	hasInitialization := false

	for _, server := range current.MCP.Servers {
		initializer := server.Initialization
		if initializer == nil {
			continue
		}

		hasInitialization = true
		if initializer.Inputs != nil {
			continue
		}

		if provisioner == nil && s.ProvisionerFor != nil {
			var err error

			provisioner, err = s.ProvisionerFor(req.RepositoryRoot)
			if err != nil {
				return current, err
			}
		}

		preparer, ok := provisioner.(CommandPreparer)
		if !ok || server.Lock == nil {
			return current, fmt.Errorf("MCP server %s requires managed initializer command preparation", server.ID)
		}

		if err := preparer.PrepareCommand(ctx, *server.Lock, initializer.Declaration.Command); err != nil {
			return current, fmt.Errorf("prepare MCP server %s initializer: %w; installations are kept; no new locks, MCP launch bindings or native configuration published", server.ID, err)
		}
	}

	if !hasInitialization {
		return current, nil
	}

	prepared, err := s.Planner.PlanWithLock(ctx, planRequest, current.MCP.NextLock)
	if err != nil {
		return current, err
	}

	if !samePreparationInputs(current, prepared) {
		return current, fmt.Errorf("configuration changed during initializer preparation; installations are kept; run apply again")
	}

	current = prepared
	if err := checkInitializationDecisions(current, req.InitializationDecisions); err != nil {
		return current, err
	}

	for _, server := range current.MCP.Servers {
		if server.Initialization != nil && server.Initialization.Inputs == nil {
			return current, fmt.Errorf("MCP server %s initializer is still pending; no configuration published", server.ID)
		}
	}

	if needsReview {
		approved, err := req.Confirm(ctx, current)
		if err != nil {
			return current, err
		}

		if !approved {
			return current, fmt.Errorf("apply cancelled after initializer preparation; installations are kept; no initializer executed or configuration published")
		}
	}

	rechecked, err := s.Planner.PlanWithLock(ctx, planRequest, current.MCP.NextLock)
	if err != nil {
		return current, err
	}

	if !planning.Equal(current, rechecked) {
		return current, fmt.Errorf("configuration changed during initializer review; run apply again")
	}

	workspace, err := state.OpenWorkspace(req.RepositoryRoot)
	if err != nil {
		return current, err
	}
	defer workspace.Close()

	expected := current
	expected.MCP.Servers = slices.Clone(current.MCP.Servers)

	for index, server := range current.MCP.Servers {
		initializer := server.Initialization
		if initializer == nil {
			continue
		}

		name, err := initialization.AttemptPath(server.ID)
		if err != nil {
			return current, err
		}

		if err := workspace.Check(name, initializer.Before); err != nil {
			return current, err
		}

		action, err := initialization.Execute(ctx, *initializer.Inputs, initializer.Decision, req.InitializerOutput, req.InitializerErrorOutput)
		if err != nil {
			return current, fmt.Errorf("%w; %d initializer(s) completed; no new locks, MCP launch bindings or native configuration published", err, result.Initialized)
		}

		if action == initialization.Reuse {
			result.InitializationReused++
			previous, err := initialization.DecodeAttempt(initializer.Before.Content)
			if err != nil {
				return current, err
			}

			if previous.FormatVersion != 1 {
				continue
			}
		} else {
			result.Initialized++
		}

		attempt, err := initialization.NewAttempt(*initializer.Inputs)
		if err != nil {
			return current, err
		}

		attempt.Status = initialization.Succeeded
		content, err := attempt.Encode()
		if err != nil {
			return current, err
		}

		next := *initializer
		next.Before = state.Snapshot{
			Exists:  true,
			Content: content,
		}
		next.Requirement = initialization.Unchanged
		expected.MCP.Servers[index].Initialization = &next
	}

	fresh, err := s.Planner.PlanWithLock(ctx, planRequest, current.MCP.NextLock)
	if err != nil {
		return current, fmt.Errorf("recheck after initialization: %w; initializer effects are kept; no configuration published", err)
	}

	if !planning.Equal(expected, fresh) {
		return current, fmt.Errorf("configuration changed during initialization; completed effects are kept; no new locks, MCP launch bindings or native configuration published; run apply again")
	}

	return fresh, nil
}
