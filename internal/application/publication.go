package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/state"
)

type publicationWorkspace interface {
	ReplaceFile(string, state.Snapshot, state.Snapshot, os.FileMode) error
	Restore(string, state.Snapshot, state.Snapshot, os.FileMode) error
}

type publicationWrite struct {
	path          string
	before        state.Snapshot
	after         state.Snapshot
	mode          os.FileMode
	configuration bool
}

// publish writes the shared lock and configuration, then commits ownership.
// Before ownership succeeds, returned errors undo completed writes when their
// contents still match. Cleanup ignores cancellation and leaves directories.
// The in-memory write list cannot recover from process termination or power loss.
func publish(ctx context.Context, workspace publicationWorkspace, current planning.Result, result Result) (Result, error) {
	var writes []publicationWrite
	lock := state.Snapshot{
		Exists:  true,
		Content: current.MCP.LockContent,
	}
	if len(lock.Content) != 0 && !state.EqualSnapshot(current.MCP.BeforeLock, lock) {
		writes = append(writes, publicationWrite{
			path:   current.MCP.LockPath,
			before: current.MCP.BeforeLock,
			after:  lock,
			mode:   0644,
		})
	}

	for _, change := range current.Changes {
		mode := os.FileMode(0644)
		if change.File.Path == mcp.LaunchPath {
			mode = 0600
		}

		if change.After.Executable != nil && *change.After.Executable {
			mode = 0755
		}

		writes = append(writes, publicationWrite{
			path:          change.File.Path,
			before:        change.Before,
			after:         change.After,
			mode:          mode,
			configuration: true,
		})
	}

	commitOwnership := len(current.Changes) != 0 || current.OwnershipChanged
	var ownership []byte
	if commitOwnership {
		content, err := json.MarshalIndent(current.NextOwnership, "", "  ")
		if err != nil {
			return result, fmt.Errorf("encode ownership: %w", err)
		}

		ownership = append(content, '\n')
	}

	completed := 0
	stopped := func(cause error) (Result, error) {
		restored := 0
		var remaining []string
		for index := completed - 1; index >= 0; index-- {
			write := writes[index]
			if err := workspace.Restore(write.path, write.after, write.before, write.mode); err != nil {
				remaining = append(remaining, fmt.Sprintf("%q", write.path))
				cause = errors.Join(cause, fmt.Errorf("undo publication of %s: %w", write.path, err))
				continue
			}

			restored++
		}

		repair := ""
		if len(remaining) != 0 {
			repair = fmt.Sprintf("; manual repair required for %s: preserve edits, restore prior owned content or relocate new outputs before retrying", strings.Join(remaining, ", "))
		}

		return result, fmt.Errorf("apply stopped after %d configuration file write(s): %w; rollback restored or removed %d of %d published file(s)%s; completed installations and initializer effects are kept; created directories are kept", result.Changed, cause, restored, completed, repair)
	}

	for _, write := range writes {
		if err := ctx.Err(); err != nil {
			return stopped(err)
		}

		if err := workspace.ReplaceFile(write.path, write.before, write.after, write.mode); err != nil {
			return stopped(fmt.Errorf("publish %s: %w", write.path, err))
		}

		completed++
		if write.configuration {
			result.Changed++
		}
	}

	if commitOwnership {
		if err := ctx.Err(); err != nil {
			return stopped(err)
		}

		if err := workspace.ReplaceFile(planning.OwnershipPath, current.Ownership, state.Snapshot{
			Exists:  true,
			Content: ownership,
		}, 0600); err != nil {
			return stopped(fmt.Errorf("publish ownership: %w", err))
		}

		// Successful ownership publication ends rollback, even if cancellation
		// arrives immediately afterward.
		result.OwnershipChanged = true
	}

	return result, nil
}
