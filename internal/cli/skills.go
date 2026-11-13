package cli

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/state"
)

func skillInvocationText(names []string) string {
	commands := make([]string, len(names))

	for index, name := range names {
		commands[index] = "/" + name
	}

	return strings.Join(commands, ", ")
}

func (p *presenter) skillReview(skills map[string]adapter.SkillCompilation) {
	for _, id := range slices.Sorted(maps.Keys(skills)) {
		skill := skills[id]
		p.section("Skill " + terminalText(id))
		p.field("Native name", skill.Metadata.Name)
		p.field("Description", skill.Metadata.Description)
		p.field("Source dir", skill.Source+" (relative to manifest directory)")
		p.field("Native dir", skill.Directory)
		p.field("Invoke", skillInvocationText(skill.InvocationNames))

		if skill.Metadata.License != nil {
			p.field("License", strconv.Quote(*skill.Metadata.License))
		}

		if skill.Metadata.Compatibility != nil {
			p.field("Compatibility", strconv.Quote(*skill.Metadata.Compatibility))
		}

		if skill.Metadata.Metadata != nil {
			p.field("Metadata", jsonText(skill.Metadata.Metadata))
		}

		for _, file := range skill.Files {
			mode := "0644"

			if file.Executable {
				mode = "0755"
			}

			p.field("File mapping", file.Source+" -> "+file.Output)
			p.field("File mode", mode+" for new files")
			p.field("Owner execute", strconv.FormatBool(file.Executable)+" required on updates")
		}

		for _, disclosure := range skill.Disclosures {
			p.note(disclosure)
		}
	}
}

func (p *presenter) binarySkillChange(before, after state.Snapshot) {
	p.field("Content", "binary supporting file; bytes preserved")

	for _, entry := range []struct {
		label    string
		snapshot state.Snapshot
	}{
		{
			label:    "Before",
			snapshot: before,
		},
		{
			label:    "After",
			snapshot: after,
		},
	} {
		value := "absent"

		if entry.snapshot.Exists {
			value = fmt.Sprintf("%d bytes; sha256=%x", len(entry.snapshot.Content), sha256.Sum256(entry.snapshot.Content))
		}

		p.field(entry.label, value)
	}
}
