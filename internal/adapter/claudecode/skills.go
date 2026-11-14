package claudecode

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
	invocations := make(map[string]string)

	for _, id := range slices.Sorted(maps.Keys(skills)) {
		skill := skills[id]
		name := skill.Metadata.Name

		if err := spec.ValidateNativeName(name); err != nil {
			return nil, nil, fmt.Errorf("skill %q name: %w", id, err)
		}

		if strings.Trim(name, " ") != name || strings.Contains(name, "  ") {
			return nil, nil, fmt.Errorf("skill %q name: Claude Code permits only single spaces between words", id)
		}

		for _, character := range name {
			if !unicode.IsPrint(character) || character == '<' || character == '>' {
				return nil, nil, fmt.Errorf("skill %q name: Claude Code rejects control, format, private-use, unassigned, angle-bracket and irregular whitespace characters", id)
			}
		}

		if id == "synced" || id == "anthropic-skills" || name == "anthropic-skills" || strings.HasPrefix(name, "anthropic-skills:") {
			return nil, nil, fmt.Errorf("skill %q: Claude Code reserves the synced directory and anthropic-skills namespace; choose another resource ID or native name", id)
		}

		if skill.Metadata.Compatibility != nil && utf8.RuneCountInString(*skill.Metadata.Compatibility) > 500 {
			return nil, nil, fmt.Errorf("skill %q compatibility: Claude Code accepts at most 500 characters", id)
		}

		for _, file := range skill.Source.Files {
			if file.Path == ".claude-plugin/plugin.json" {
				return nil, nil, fmt.Errorf("skill %q: Claude Code skill-directory plugins are not implemented (.claude-plugin/plugin.json)", id)
			}
		}

		for _, invocation := range []string{name, id} {
			if previous, found := invocations[invocation]; found && previous != id {
				return nil, nil, fmt.Errorf("skill %q: Claude Code invocation name %q conflicts with skill %q", id, invocation, previous)
			}

			invocations[invocation] = id
		}
	}

	files, compiled, err := adapter.CompileSkills(skills, skillDirectory)
	if err != nil {
		return nil, nil, err
	}

	for id, skill := range compiled {
		skill.InvocationNames = []string{skill.Metadata.Name}

		if id != skill.Metadata.Name {
			skill.InvocationNames = append(skill.InvocationNames, id)
		}

		skill.Disclosures = []string{
			"User and model invocation inherit Claude Code defaults. Tools, approvals and model stay with the session; this skill grants no additional tools.",
			"The native name and directory resource ID can both invoke the skill. Other skill locations and client settings can shadow or disable it.",
			"Claude Code can expand argument/environment placeholders and execute dynamic-context commands in the body when invoked. OpenLune preserves that content and never executes it.",
			"License, compatibility and metadata remain descriptive source data; OpenLune does not enforce prerequisites.",
			"Skill rendering follows the Claude Code 2.1.318 documentation reference; discovery and invocation remain runtime-unqualified.",
		}

		if utf8.RuneCountInString(skill.Metadata.Description) > 1536 {
			skill.Disclosures = append(skill.Disclosures, "Claude Code truncates the description to 1536 characters in its skill listing; the source and rendered file remain complete.")
		}

		compiled[id] = skill
	}

	return files, compiled, nil
}
