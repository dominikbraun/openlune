package adapter

import (
	"bytes"
	"maps"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

// InstructionsCompilation shows where declared instructions apply. Nil Paths
// means the whole repository.
type InstructionsCompilation struct {
	Paths []string
}

// ScopedInstructions renders one entry with paths as a native file, or returns
// the deviation naming what the client does instead and no file.
type ScopedInstructions func(id string, instructions spec.Instructions) (artifact.File, string)

// CompileInstructions publishes the repository-wide entry unchanged at
// projectPath and each scoped entry through scoped. Each entry is its own
// resource; scoped renders only path and content.
func CompileInstructions(instructions map[string]spec.Instructions, projectPath string, scoped ScopedInstructions, result *Compilation) {
	if len(instructions) == 0 {
		return
	}

	result.Instructions = make(map[string]InstructionsCompilation, len(instructions))

	for _, id := range slices.Sorted(maps.Keys(instructions)) {
		entry := instructions[id]
		result.Instructions[id] = InstructionsCompilation{Paths: slices.Clone(entry.Paths)}
		file := artifact.File{
			Path:    projectPath,
			Content: bytes.Clone(entry.Source.Content),
		}

		if entry.Paths != nil {
			var deviation string

			file, deviation = scoped(id, entry)
			if deviation != "" {
				result.Deviate(spec.InstructionsKind, id, deviation)

				continue
			}
		}

		file.Resource = spec.Resource{
			Kind: spec.InstructionsKind,
			ID:   id,
		}
		result.Files = append(result.Files, file)
	}
}

// CommaSeparatedPaths joins patterns for native fields that split on commas,
// without spaces so the result does not rely on the client trimming them. It
// reports false when a pattern contains a comma, such as a brace expansion,
// because the client would split that pattern apart.
func CommaSeparatedPaths(patterns []string) (string, bool) {
	if slices.ContainsFunc(patterns, func(pattern string) bool { return strings.Contains(pattern, ",") }) {
		return "", false
	}

	return strings.Join(patterns, ","), true
}
