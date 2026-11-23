package application

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/dominikbraun/openlune/internal/mcp"
	"github.com/dominikbraun/openlune/internal/planning"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"
)

type publicationWorkspace interface {
	ReplaceFile(string, state.Snapshot, state.Snapshot, os.FileMode) error
	RemoveFile(string, state.Snapshot) error
	RemoveEmptyDirectory(string) bool
	Restore(string, state.Snapshot, state.Snapshot, os.FileMode) error
}

type publicationWrite struct {
	path   string
	before state.Snapshot
	after  state.Snapshot
	mode   os.FileMode
}

// publish writes and removes configuration, then commits ownership.
// Before ownership succeeds, returned errors undo completed writes and removals
// when their contents still match. Cleanup ignores cancellation and leaves
// directories. A restored removal gets default permissions.
// After ownership succeeds, directories emptied by removing a skill's files are
// removed up to the skill's own directory.
// The in-memory write list cannot recover from process termination or power loss.
func publish(ctx context.Context, workspace publicationWorkspace, current planning.Result, result Result) (Result, error) {
	var writes []publicationWrite

	for _, change := range current.Changes {
		mode := os.FileMode(0644)
		if change.File.Path == mcp.LaunchPath {
			mode = 0600
		}

		if executable := cmp.Or(change.After.Executable, change.Before.Executable); executable != nil && *executable {
			mode = 0755
		}

		writes = append(writes, publicationWrite{
			path:   change.File.Path,
			before: change.Before,
			after:  change.After,
			mode:   mode,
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
			undo := workspace.Restore
			if !write.after.Exists {
				undo = workspace.ReplaceFile
			}

			if err := undo(write.path, write.after, write.before, write.mode); err != nil {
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

		return result, fmt.Errorf("apply stopped after %d configuration file write(s): %w; rollback restored or removed %d of %d published file(s)%s; completed installations and initializer effects are kept; created directories are kept", completed, cause, restored, completed, repair)
	}

	for _, write := range writes {
		if err := ctx.Err(); err != nil {
			return stopped(err)
		}

		if !write.after.Exists {
			if err := workspace.RemoveFile(write.path, write.before); err != nil {
				return stopped(fmt.Errorf("remove %s: %w", write.path, err))
			}

			completed++
			result.Removed++

			continue
		}

		if err := workspace.ReplaceFile(write.path, write.before, write.after, write.mode); err != nil {
			return stopped(fmt.Errorf("publish %s: %w", write.path, err))
		}

		completed++
		result.Changed++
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

	for _, change := range current.Changes {
		if change.After.Exists || change.File.Resource.Kind != spec.SkillKind {
			continue
		}

		// Skill files are published below a directory named after the resource.
		// Stop there: owning files does not make the shared parent OpenLune's.
		index := strings.LastIndex(change.File.Path, "/"+change.File.Resource.ID+"/")
		if index < 0 {
			continue
		}

		skillDirectory := change.File.Path[:index+1+len(change.File.Resource.ID)]

		for directory := path.Dir(change.File.Path); len(directory) >= len(skillDirectory) && workspace.RemoveEmptyDirectory(directory); {
			directory = path.Dir(directory)
		}
	}

	return result, nil
}
