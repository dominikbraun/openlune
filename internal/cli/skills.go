package cli

import (
	"crypto/sha256"
	"fmt"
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

// skillDetails adds source metadata and every published file.
func skillDetails(item *entry, skill adapter.SkillCompilation) {
	item.add("source", terminalText(skill.Source))
	item.add("output", terminalText(skill.Directory))

	if skill.Metadata.License != nil {
		item.add("license", terminalText(*skill.Metadata.License))
	}

	if skill.Metadata.Compatibility != nil {
		item.add("compatibility", terminalText(*skill.Metadata.Compatibility))
	}

	if skill.Metadata.Metadata != nil {
		item.add("metadata", terminalText(jsonText(skill.Metadata.Metadata)))
	}

	for _, file := range skill.Files {
		name := strings.TrimPrefix(file.Output, skill.Directory+"/")
		if file.Executable {
			name += " (executable)"
		}

		item.add("file", terminalText(name))
	}
}

func (p *presenter) binarySkillChange(before, after state.Snapshot) {
	for _, entry := range []struct {
		label    string
		snapshot state.Snapshot
	}{
		{
			label:    "before",
			snapshot: before,
		},
		{
			label:    "after ",
			snapshot: after,
		},
	} {
		value := "absent"

		if entry.snapshot.Exists {
			value = fmt.Sprintf("binary, %d bytes, sha256=%x", len(entry.snapshot.Content), sha256.Sum256(entry.snapshot.Content))
		}

		p.line(detailIndent+p.styled(p.muted, entry.label+"  "), value)
	}
}
