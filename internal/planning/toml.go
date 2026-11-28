package planning

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/dominikbraun/openlune/internal/artifact"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

func decodeDocument(content []byte, format string) (any, error) {
	if format != "toml" {
		return decodeJSON(content)
	}

	var document map[string]any
	if err := toml.Unmarshal(content, &document); err != nil {
		return nil, err
	}

	if document == nil {
		document = make(map[string]any)
	}

	return document, nil
}

func encodeDocument(document map[string]any, before []byte, format string, entries []artifact.Entry) ([]byte, error) {
	if format != "toml" {
		content, err := json.MarshalIndent(document, "", "  ")

		return append(content, '\n'), err
	}

	content := bytes.Clone(before)

	for _, entry := range entries {
		value := document[entry.Object].(map[string]any)[entry.Key]
		updated, err := replaceTOMLEntry(content, []string{entry.Object, entry.Key}, value, document)
		if err != nil {
			return nil, fmt.Errorf("render TOML entry %s#/%s/%s: %w", entry.Path, entry.Object, entry.Key, err)
		}

		content = updated
	}

	// Validate the resulting document, including duplicate/redefined tables.
	if _, err := decodeDocument(content, "toml"); err != nil {
		return nil, fmt.Errorf("render shared TOML: %w", err)
	}

	return content, nil
}

type tomlEdit struct {
	start   int
	end     int
	content []byte
}

// replaceTOMLEntry edits only the entry. Its own lines go as whole lines, with
// the comments on and between them, whether it is removed (a nil value) or
// rewritten; an entry inside an inline value is re-encoded with that value.
// Re-encoding the whole document would discard comments and normalize unrelated
// literal strings, numbers and dates in contributor configuration.
func replaceTOMLEntry(content []byte, target []string, value any, document map[string]any) ([]byte, error) {
	var parser unstable.Parser
	parser.Reset(content)
	var table []string
	var edits []tomlEdit
	inserted := false

	for parser.NextExpression() {
		node := parser.Expression()
		keys := tomlKeys(node)

		switch node.Kind {
		case unstable.Table, unstable.ArrayTable:
			table = keys
			if hasKeyPrefix(table, target) {
				key := node.Child()
				start := bytes.LastIndexByte(content[:key.Raw.Offset], '\n') + 1
				end := bytes.IndexByte(content[key.Raw.Offset:], '\n')
				if end < 0 {
					end = len(content)
				} else {
					end += int(key.Raw.Offset) + 1
				}

				edits = append(edits, tomlEdit{
					start: start,
					end:   end,
				})
			}
		case unstable.KeyValue:
			full := append(slices.Clone(table), keys...)
			if hasKeyPrefix(full, target) {
				edits = append(edits, tomlEdit{
					start: int(node.Raw.Offset),
					end:   int(node.Raw.Offset + node.Raw.Length),
				})
			} else if hasKeyPrefix(target, full) {
				var parent any = document
				for _, key := range full {
					parent = parent.(map[string]any)[key]
				}

				encoded, err := inlineTOML(parent)
				if err != nil {
					return nil, err
				}

				edits = append(edits, tomlEdit{
					start:   int(node.Value().Raw.Offset),
					end:     int(node.Raw.Offset + node.Raw.Length),
					content: encoded,
				})
				inserted = true
			}
		}
	}

	if err := parser.Error(); err != nil {
		return nil, err
	}

	// The old lines of a rewritten entry go like those of a removed one; left
	// behind as blank lines, they would pile up with each rewrite.
	edits = wholeLineRemovals(content, edits)

	slices.SortFunc(edits, func(left, right tomlEdit) int { return right.start - left.start })

	for _, edit := range edits {
		content = append(append(append([]byte(nil), content[:edit.start]...), edit.content...), content[edit.end:]...)
	}

	if !inserted && value != nil {
		var header bytes.Buffer
		header.WriteByte('[')

		for index, key := range target {
			if index != 0 {
				header.WriteByte('.')
			}

			quoted, _ := json.Marshal(key)
			header.Write(quoted)
		}

		header.WriteString("]\n")

		// Nested tables stay inline; a separate table header would need the
		// entry's full path to remain part of it.
		var encoded bytes.Buffer
		if err := toml.NewEncoder(&encoded).SetTablesInline(true).Encode(value); err != nil {
			return nil, err
		}

		// A blank line sets the entry apart from what precedes it.
		if len(content) != 0 {
			if content[len(content)-1] != '\n' {
				content = append(content, '\n')
			}

			content = append(content, '\n')
		}

		content = append(content, header.Bytes()...)
		content = append(content, encoded.Bytes()...)
	}

	return content, nil
}

func inlineTOML(value any) ([]byte, error) {
	var output bytes.Buffer
	err := toml.NewEncoder(&output).SetTablesInline(true).SetMarshalJSONNumbers(true).Encode(map[string]any{"value": value})
	if err != nil {
		return nil, err
	}

	_, encoded, _ := bytes.Cut(output.Bytes(), []byte(" = "))

	return bytes.TrimSpace(encoded), nil
}

func tomlKeys(node *unstable.Node) []string {
	var keys []string
	if node.Kind != unstable.Table && node.Kind != unstable.ArrayTable && node.Kind != unstable.KeyValue {
		return nil
	}

	iterator := node.Key()
	for iterator.Next() {
		keys = append(keys, string(iterator.Node().Data))
	}

	return keys
}

func hasKeyPrefix(value, prefix []string) bool {
	return len(value) >= len(prefix) && slices.Equal(value[:len(prefix)], prefix)
}

// wholeLineRemovals widens the deletions of an entry's lines to complete lines
// and joins neighbouring ones, so the entry leaves no run of blank lines where
// it stood. Blank lines before it go with it, except one where no blank line
// follows it, which keeps what stood around it apart. Comment lines between its
// own lines go too; they would otherwise read as describing the next entry.
// Other bytes are untouched.
func wholeLineRemovals(content []byte, edits []tomlEdit) []tomlEdit {
	slices.SortFunc(edits, func(left, right tomlEdit) int { return left.start - right.start })
	var result []tomlEdit

	for _, edit := range edits {
		if edit.content != nil {
			result = append(result, edit)

			continue
		}

		edit.start = bytes.LastIndexByte(content[:edit.start], '\n') + 1

		if edit.end == 0 || content[edit.end-1] != '\n' {
			if next := bytes.IndexByte(content[edit.end:], '\n'); next < 0 {
				edit.end = len(content)
			} else {
				edit.end += next + 1
			}
		}

		if last := len(result) - 1; last >= 0 && result[last].content == nil && blankOrComments(content[result[last].end:edit.start]) {
			result[last].end = edit.end

			continue
		}

		result = append(result, edit)
	}

	for index := range result {
		edit := &result[index]
		if edit.content != nil {
			continue
		}

		if kept := len(bytes.TrimRight(content[:edit.start], " \t\r\n")); kept == 0 {
			edit.start = 0
			edit.end = len(content) - len(bytes.TrimLeft(content[edit.end:], "\r\n"))
		} else {
			blank := kept + bytes.IndexByte(content[kept:edit.start], '\n') + 1
			following := bytes.TrimLeft(content[edit.end:], " \t\r")

			if blank < edit.start && len(following) != 0 && following[0] != '\n' {
				blank += bytes.IndexByte(content[blank:edit.start], '\n') + 1
			}

			edit.start = blank
		}
	}

	return result
}

func blankOrComments(lines []byte) bool {
	for line := range bytes.Lines(lines) {
		if line = bytes.TrimSpace(line); len(line) != 0 && line[0] != '#' {
			return false
		}
	}

	return true
}
