package planning

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/spec"
)

// validateSkillOutputSeparation keeps generated files out of source snapshots.
// Sources resolve symlinks. Output paths cannot contain symlinks under the
// workspace writer's contract, so they resolve from the canonical repository.
func validateSkillOutputSeparation(repositoryRoot, manifestPath string, setup spec.Setup, compilation adapter.Compilation, lockPath string) error {
	if len(setup.Skills) == 0 {
		return nil
	}

	root, err := filepath.EvalSymlinks(repositoryRoot)
	if err != nil {
		return fmt.Errorf("resolve skill repository: %w", err)
	}

	outputs := []string{OwnershipPath}
	for _, file := range compilation.Files {
		outputs = append(outputs, file.Path)
	}

	for _, entry := range compilation.Entries {
		outputs = append(outputs, entry.Path)
	}

	if len(setup.MCP) != 0 && lockPath != "" {
		outputs = append(outputs, lockPath)
	}

	for _, id := range slices.Sorted(maps.Keys(setup.Skills)) {
		skill := setup.Skills[id]
		source, err := filepath.EvalSymlinks(filepath.Join(repositoryRoot, filepath.Dir(filepath.FromSlash(manifestPath)), filepath.FromSlash(skill.Source.Path)))
		if err != nil {
			return fmt.Errorf("skill %s: resolve source %q: %w", id, skill.Source.Path, err)
		}

		for _, output := range outputs {
			relative, err := filepath.Rel(source, filepath.Join(root, filepath.FromSlash(output)))
			if err != nil {
				return fmt.Errorf("skill %s: compare source and output %q: %w", id, output, err)
			}

			if relative == "." || relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				return fmt.Errorf("skill %s: source %q contains generated output %q; use a source directory separate from generated outputs", id, skill.Source.Path, output)
			}
		}
	}

	return nil
}
