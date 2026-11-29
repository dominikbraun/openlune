// Shared Agent Skills keep SKILL.md metadata and supporting files together:
// https://agentskills.io/specification
package adapter

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

// CompileSkills copies loaded skill files into resource-ID directories and
// records their output paths and executable requirements. Invocation names
// default to the native name; the caller checks client-specific metadata and
// adds native invocation behavior. This function reads and writes no files and
// executes nothing.
func CompileSkills(skills map[string]spec.Skill, directory string) ([]artifact.File, map[string]SkillCompilation, error) {
	if len(skills) == 0 {
		return nil, nil, nil
	}

	var files []artifact.File
	compiled := make(map[string]SkillCompilation, len(skills))

	for _, id := range slices.Sorted(maps.Keys(skills)) {
		skill := skills[id]
		rendered := SkillCompilation{
			Metadata:        skill.Metadata,
			Source:          skill.Source.Path,
			Directory:       path.Join(directory, id),
			InvocationNames: []string{skill.Metadata.Name},
		}

		for _, source := range skill.Source.Files {
			if !validSkillFilePath(source.Path) {
				return nil, nil, fmt.Errorf("skill %q: invalid supporting file path %q", id, source.Path)
			}

			executable := source.Executable
			output := path.Join(rendered.Directory, source.Path)
			files = append(files, artifact.File{
				Resource: spec.Resource{
					Kind: spec.SkillKind,
					ID:   id,
				},
				Path:       output,
				Content:    bytes.Clone(source.Content),
				Executable: &executable,
			})
			rendered.Files = append(rendered.Files, SkillFileMapping{
				Output:     output,
				Executable: executable,
			})
		}

		compiled[id] = rendered
	}

	return files, compiled, nil
}

// AllowsSkillPath checks the native directory and portable source path rules.
// It does not authorize publication or grant ownership of any directory.
func AllowsSkillPath(name, directory string) bool {
	relative, found := strings.CutPrefix(name, directory+"/")
	if !found {
		return false
	}

	id, file, found := strings.Cut(relative, "/")

	return found && spec.ValidResourceID(id) && validSkillFilePath(file)
}

func validSkillFilePath(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, "\\:\x00")
}
