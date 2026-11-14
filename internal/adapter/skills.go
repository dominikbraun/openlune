package adapter

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

var skillIDPattern = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$`)

const skillFilename = "SKILL.md"

// CompileSkills copies loaded skill files into resource-ID directories and
// records their source mappings and executable requirements. The caller checks
// client-specific metadata and fills in native invocation behavior. This function
// reads and writes no files and executes nothing.
func CompileSkills(skills map[string]spec.Skill, directory string) ([]artifact.File, map[string]SkillCompilation, error) {
	if len(skills) == 0 {
		return nil, nil, nil
	}

	var files []artifact.File
	compiled := make(map[string]SkillCompilation, len(skills))
	names := make(map[string]string)

	for _, id := range slices.Sorted(maps.Keys(skills)) {
		skill := skills[id]

		if len(id) > 64 || !skillIDPattern.MatchString(id) {
			return nil, nil, fmt.Errorf("skill %q: invalid resource ID", id)
		}

		if previous, found := names[skill.Metadata.Name]; found {
			return nil, nil, fmt.Errorf("skill %q: duplicate native name %q, also used by skill %q", id, skill.Metadata.Name, previous)
		}

		names[skill.Metadata.Name] = id
		metadata := skill.Metadata
		metadata.Metadata = maps.Clone(metadata.Metadata)

		if metadata.License != nil {
			value := *metadata.License
			metadata.License = &value
		}

		if metadata.Compatibility != nil {
			value := *metadata.Compatibility
			metadata.Compatibility = &value
		}

		rendered := SkillCompilation{
			Metadata:  metadata,
			Source:    skill.Source.Path,
			Directory: path.Join(directory, id),
		}
		sourceFiles := slices.Clone(skill.Source.Files)
		slices.SortFunc(sourceFiles, func(left, right spec.SkillFile) int {
			return strings.Compare(left.Path, right.Path)
		})
		seen := make(map[string]bool)

		for _, source := range sourceFiles {
			if !validSkillFilePath(source.Path) {
				return nil, nil, fmt.Errorf("skill %q: invalid supporting file path %q", id, source.Path)
			}

			if seen[source.Path] {
				return nil, nil, fmt.Errorf("skill %q: duplicate output path %q", id, source.Path)
			}

			for parent := path.Dir(source.Path); parent != "."; parent = path.Dir(parent) {
				if seen[parent] {
					return nil, nil, fmt.Errorf("skill %q: output path %q is both a file and a directory", id, parent)
				}
			}

			seen[source.Path] = true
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
				Source:     path.Join(skill.Source.Path, source.Path),
				Output:     output,
				Executable: executable,
			})
		}

		if !seen[skillFilename] {
			return nil, nil, fmt.Errorf("skill %q: %s is missing from the loaded source", id, skillFilename)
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

	return found && len(id) <= 64 && skillIDPattern.MatchString(id) && validSkillFilePath(file)
}

func validSkillFilePath(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.HasPrefix(name, "~") && !strings.ContainsAny(name, "\\:\x00")
}
