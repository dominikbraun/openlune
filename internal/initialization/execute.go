package initialization

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/dominikbraun/openlune/internal/state"
)

// Execute runs or reuses one reviewed initializer and returns the completed
// action. Reusing a compatible version-1 or version-2 success upgrades its
// attempt without running the command. Other reuse writes no files. Call only
// after ordinary apply approval. Decision supplies the separate retry or rerun choice; it does not
// replace that approval.
//
// Inputs must contain the selected executable and complete environment. Execute
// does not look up commands, acquire mise or install tools. The caller owns
// managed installation checks and must prevent concurrent applies or changes to
// inputs and storage. Execute checks the root, executable and saved attempt.
//
// Execution uses literal arguments, the repository root and only the supplied
// environment. Standard input is EOF. Nil output writers discard output. Context
// cancellation kills the direct child; descendant supervision is not provided.
// Failed or interrupted execution can leave effects that need manual cleanup.
func Execute(ctx context.Context, inputs Inputs, decision Decision, output, errorOutput io.Writer) (Action, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("MCP server %s initialization canceled before execution: %w", inputs.ServerID, err)
	}

	attempt, err := NewAttempt(inputs)
	if err != nil {
		return "", err
	}

	repositoryRoot, err := filepath.EvalSymlinks(inputs.RepositoryRoot)
	if err != nil {
		return "", fmt.Errorf("MCP server %s initialization root: %w", inputs.ServerID, err)
	}

	if repositoryRoot != inputs.RepositoryRoot {
		return "", fmt.Errorf("MCP server %s initialization requires the canonical repository root", inputs.ServerID)
	}

	workspace, err := state.OpenWorkspace(repositoryRoot)
	if err != nil {
		return "", fmt.Errorf("MCP server %s initialization state: %w", inputs.ServerID, err)
	}
	defer workspace.Close()

	attemptPath, err := AttemptPath(inputs.ServerID)
	if err != nil {
		return "", err
	}

	before, err := workspace.Read(attemptPath)
	if err != nil {
		return "", fmt.Errorf("MCP server %s read initialization attempt: %w", inputs.ServerID, err)
	}

	var previous *Attempt

	if before.Exists {
		saved, err := DecodeAttempt(before.Content)
		if err != nil {
			return "", fmt.Errorf("MCP server %s read %s: %w", inputs.ServerID, attemptPath, err)
		}

		previous = &saved
	}

	requirement, err := Assess(inputs, previous)
	if err != nil {
		return "", err
	}

	action, err := requirement.Authorize(decision)
	if err != nil {
		return "", fmt.Errorf("MCP server %s: %w", inputs.ServerID, err)
	}

	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("MCP server %s initialization canceled before execution: %w", inputs.ServerID, err)
	}

	if action == Reuse {
		if previous.FormatVersion < 3 {
			attempt.Status = Succeeded
			if _, err := publishAttempt(workspace, attemptPath, before, attempt); err != nil {
				return "", fmt.Errorf("MCP server %s upgrade reused initialization attempt (initializer did not run): %w", inputs.ServerID, err)
			}
		}

		return Reuse, nil
	}

	info, err := os.Stat(inputs.Executable)
	if err != nil {
		return "", fmt.Errorf("MCP server %s inspect initializer executable: %w", inputs.ServerID, err)
	}

	if !info.Mode().IsRegular() || info.Mode().Perm()&0100 == 0 {
		return "", fmt.Errorf("MCP server %s initializer %s must be a regular owner-executable file", inputs.ServerID, inputs.Executable)
	}

	command := exec.CommandContext(ctx, inputs.Executable, inputs.Declaration.Arguments...)
	command.Dir = repositoryRoot
	command.Env = make([]string, 0, len(inputs.Environment))

	for _, name := range slices.Sorted(maps.Keys(inputs.Environment)) {
		command.Env = append(command.Env, name+"="+inputs.Environment[name])
	}

	command.Stdout = output
	command.Stderr = errorOutput

	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("MCP server %s initialization canceled before execution: %w", inputs.ServerID, err)
	}

	started, err := publishAttempt(workspace, attemptPath, before, attempt)
	if err != nil {
		return "", fmt.Errorf("MCP server %s save started initialization attempt (initializer did not run): %w", inputs.ServerID, err)
	}

	runError := command.Start()
	startedProcess := runError == nil
	if startedProcess {
		runError = command.Wait()
	}

	if err := ctx.Err(); err != nil {
		runError = errors.Join(runError, err)
	}

	attempt.Status = Succeeded
	if runError != nil {
		attempt.Status = Failed
	}

	_, saveError := publishAttempt(workspace, attemptPath, started, attempt)
	if runError != nil || saveError != nil {
		var operationError error

		if runError != nil {
			operation := "run initializer"
			if !startedProcess {
				operation = "start initializer (process did not start)"
			}

			operationError = fmt.Errorf("%s: %w", operation, runError)
		}

		if saveError != nil {
			publicationError := fmt.Errorf("save %s initialization attempt: %w", attempt.Status, saveError)
			if runError == nil {
				publicationError = fmt.Errorf("initializer exited successfully, but %w", publicationError)
			}

			operationError = errors.Join(operationError, publicationError)
		}

		return "", fmt.Errorf("MCP server %s initialization: %w; initializer and installation effects may remain in %s; inspect the effects and saved attempt at %s, perform any manual cleanup, then explicitly retry with --retry-init %s", inputs.ServerID, operationError, repositoryRoot, attemptPath, inputs.ServerID)
	}

	return Run, nil
}

func publishAttempt(workspace *state.Workspace, name string, before state.Snapshot, attempt Attempt) (state.Snapshot, error) {
	content, err := attempt.Encode()
	if err != nil {
		return state.Snapshot{}, err
	}

	if err := workspace.Replace(name, before, content, 0600); err != nil {
		return state.Snapshot{}, err
	}

	return state.Snapshot{
		Exists:  true,
		Content: content,
	}, nil
}
