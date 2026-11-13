package copilotcli

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/spec"
)

func (a Adapter) AllowsSkillFile(name, resourceID string) bool {
	return adapter.AllowsSkillPath(name, skillDirectory) && strings.HasPrefix(name, skillDirectory+"/"+resourceID+"/")
}

func compileSkills(skills map[string]spec.Skill) ([]artifact.File, map[string]adapter.SkillCompilation, error) {
	for _, id := range slices.Sorted(maps.Keys(skills)) {
		metadata := skills[id].Metadata

		if err := spec.ValidateNativeName(metadata.Name); err != nil {
			return nil, nil, fmt.Errorf("skill %q name: %w", id, err)
		}

		if utf8.RuneCountInString(metadata.Name) > 64 {
			return nil, nil, fmt.Errorf("skill %q name: Copilot CLI requires at most 64 characters", id)
		}

		for index, character := range metadata.Name {
			alphanumeric := unicode.IsLetter(character) || unicode.IsNumber(character)

			if !alphanumeric && (index == 0 || !strings.ContainsRune("-_.: ", character)) {
				return nil, nil, fmt.Errorf("skill %q name: Copilot CLI requires a leading letter or number and only letters, numbers, hyphens, underscores, dots, colons and spaces", id)
			}
		}

		if utf8.RuneCountInString(metadata.Description) > 1024 {
			return nil, nil, fmt.Errorf("skill %q description: Copilot CLI requires at most 1024 characters", id)
		}
	}

	files, compiled, err := adapter.CompileSkills(skills, skillDirectory)
	if err != nil {
		return nil, nil, err
	}

	for id, skill := range compiled {
		skill.InvocationNames = []string{skill.Metadata.Name}
		skill.Disclosures = []string{
			"User and model invocation inherit Copilot CLI defaults. Tools, approvals and model stay with the session; this skill grants no additional tools.",
			"Copilot also discovers .agents/skills and .claude/skills. Other locations, duplicate-name precedence and ignoredSkillsLocations can affect discovery.",
			"License, compatibility and metadata remain descriptive source data; OpenLune does not enforce prerequisites.",
			"Skill rendering follows the Copilot CLI 1.0.107 documentation reference. Discovery and body loading through the native skill tool passed with the repository-notes example on Copilot CLI 1.0.83, macOS arm64 and a local model stub. Other names, versions, contexts and supporting-script execution remain runtime-unqualified.",
		}
		compiled[id] = skill
	}

	return files, compiled, nil
}
