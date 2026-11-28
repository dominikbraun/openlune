package planning

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/artifact"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
	"github.com/dominikbraun/openlune/internal/state"

	"github.com/tailscale/hujson"
)

func recordIdentity(record Record) string {
	if record.Key == "" {
		return record.Path
	}

	return record.Path + "#/" + record.Object + "/" + record.Key
}

func entryIdentity(entry artifact.Entry) string {
	return recordIdentity(Record{
		Path:   entry.Path,
		Object: entry.Object,
		Key:    entry.Key,
	})
}

// Read JSON tokens so duplicate members cannot hide a conflicting definition.
// UseNumber preserves numbers instead of rounding unrelated user settings.
func decodeJSON(content []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	value, err := readJSONValue(decoder)
	if err != nil {
		return nil, err
	}

	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing JSON content")
	}

	return value, nil
}

func readJSONValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}

	switch token {
	case json.Delim('{'):
		object := make(map[string]any)

		for decoder.More() {
			nameToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}

			name, ok := nameToken.(string)
			if !ok {
				return nil, fmt.Errorf("expected a JSON member name")
			}

			if _, found := object[name]; found {
				return nil, fmt.Errorf("duplicate JSON member %q", name)
			}

			value, err := readJSONValue(decoder)
			if err != nil {
				return nil, err
			}

			object[name] = value
		}

		if _, err := decoder.Token(); err != nil {
			return nil, err
		}

		return object, nil
	case json.Delim('['):
		array := make([]any, 0)

		for decoder.More() {
			value, err := readJSONValue(decoder)
			if err != nil {
				return nil, err
			}

			array = append(array, value)
		}

		if _, err := decoder.Token(); err != nil {
			return nil, err
		}

		return array, nil
	default:
		return token, nil
	}
}

func entryHash(value any) [32]byte {
	content, _ := json.Marshal(value)

	return sha256.Sum256(content)
}

func reconcileEntries(result *Result, ownership Ownership, wholeFiles map[string]bool, agreements map[string]OutputRequirements, jsonc adapter.JSONCAdapter, listed bool, listedOutputs map[string]bool) error {
	paths := make(map[string]string)
	setFormat := func(path, format string) error {
		if previous, found := paths[path]; found && previous != format {
			return fmt.Errorf("conflicting shared-document formats at %s", path)
		}

		if format != "" && format != "toml" {
			return fmt.Errorf("unsupported shared-document format %q at %s", format, path)
		}

		paths[path] = format

		return nil
	}
	records := make(map[string]int)

	for index, record := range ownership.Records {
		if record.Key != "" {
			if _, used := record.Claims[result.Compilation.Client]; used {
				if err := setFormat(record.Path, record.Format); err != nil {
					return err
				}
			}

			records[recordIdentity(record)] = index
		} else {
			wholeFiles[record.Path] = true
		}
	}

	for _, entry := range result.Compilation.Entries {
		if err := setFormat(entry.Path, entry.Format); err != nil {
			return err
		}
	}

	seen := make(map[string]bool)
	wantedEntries := make(map[string]bool)

	for _, entry := range result.Compilation.Entries {
		wantedEntries[entryIdentity(entry)] = true
	}

	for _, name := range slices.Sorted(maps.Keys(paths)) {
		format := paths[name]
		label := "JSON"
		if format == "toml" {
			label = "TOML"
		}
		if wholeFiles[name] {
			return fmt.Errorf("whole-file and %s-entry ownership overlap at %s", label, name)
		}

		before, found := result.Observed[name]
		if !found {
			return fmt.Errorf("no target observation for %s", name)
		}

		document := make(map[string]any)

		if before.Exists {
			content := before.Content
			if format == "" && jsonc != nil && jsonc.AllowsJSONC(name) {
				// These native MCP settings accept BOM, comments and trailing commas.
				normalized, err := hujson.Standardize(append(bytes.TrimPrefix(bytes.Clone(content), []byte("\xef\xbb\xbf")), '\n'))
				if err != nil {
					return fmt.Errorf("read shared %s %s: %w", label, name, err)
				}

				content = normalized
			}

			value, err := decodeDocument(content, format)

			if err != nil {
				return fmt.Errorf("read shared %s %s: %w", label, name, err)
			}

			var ok bool
			document, ok = value.(map[string]any)
			if !ok {
				return fmt.Errorf("shared %s %s must contain an object", label, name)
			}

			if _, wrapped := document["mcpServers"]; !wrapped && len(document) != 0 && result.Compilation.Client == client.Copilot && (name == ".mcp.json" || name == ".github/mcp.json") {
				return fmt.Errorf("%s uses a bare or ambiguous Copilot MCP layout; explicitly convert it to an mcpServers object before applying", name)
			}
		}

		objectAt := func(objectName string) (map[string]any, error) {
			value, exists := document[objectName]
			if !exists {
				object := make(map[string]any)
				document[objectName] = object

				return object, nil
			}

			object, ok := value.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%s#/%s must be an object", name, objectName)
			}

			return object, nil
		}

		for _, record := range ownership.Records {
			if record.Path != name || record.Key == "" {
				continue
			}

			_, used := record.Claims[result.Compilation.Client]
			if !used && !wantedEntries[recordIdentity(record)] {
				continue
			}

			object, err := objectAt(record.Object)
			if err != nil {
				return err
			}

			value, exists := object[record.Key]

			// An undeclared entry that is already gone needs no restoring. A
			// listed client's entry is decided by the rendering instead.
			if !exists && !wantedEntries[recordIdentity(record)] || listed && wantedEntries[recordIdentity(record)] {
				continue
			}

			if !before.Exists || entryHash(value) != record.SHA256 {
				return fmt.Errorf("%s entry %s was changed or deleted after OpenLune wrote it; undo that change, then run the command again", label, recordIdentity(record))
			}
		}

		changed := false
		var changedEntry artifact.Entry
		var changedEntries []artifact.Entry

		for _, entry := range result.Compilation.Entries {
			if entry.Path != name {
				continue
			}

			record := Record{
				Claims: map[client.ID]spec.Resource{result.Compilation.Client: entry.Resource},
				Path:   entry.Path,
				Object: entry.Object,
				Format: entry.Format,
				Key:    entry.Key,
			}
			identity := recordIdentity(record)
			if seen[identity] {
				return fmt.Errorf("duplicate %s output %s", label, identity)
			}

			seen[identity] = true
			object, err := objectAt(entry.Object)
			if err != nil {
				return err
			}

			index, owned := records[identity]
			if owned && ownership.Records[index].Format != entry.Format {
				return fmt.Errorf("conflicting shared-document formats at %s", name)
			}
			previous, exists := object[entry.Key]
			if !owned && exists && !listed {
				return fmt.Errorf("%s already exists and OpenLune did not write it; rename or remove that entry, then run the command again", identity)
			}

			value, err := decodeJSON(entry.Content)
			if err != nil {
				return fmt.Errorf("adapter JSON entry %s: %w", identity, err)
			}

			if _, ok := value.(map[string]any); !ok {
				return fmt.Errorf("adapter JSON entry %s must contain an object", identity)
			}

			record.SHA256 = entryHash(value)
			if owned {
				if err := checkClaim(ownership.Records[index], result.Compilation.Client, entry.Resource, record.requirements(), agreements, listedOutputs[identity]); err != nil {
					return err
				}
			}

			if !exists || entryHash(previous) != record.SHA256 {
				if listed && exists && !(owned && entryHash(previous) == ownership.Records[index].SHA256) {
					result.Replaced = append(result.Replaced, ReplacedOutput{
						Resource:   entry.Resource,
						Path:       entry.Path,
						NativeName: entry.Key,
					})
				}

				object[entry.Key] = value
				changed = true
				changedEntry = entry
				changedEntries = append(changedEntries, entry)
				action := "create"

				if exists {
					action = "update"
				}

				result.ResourceActions[entry.Resource] = action
				result.writes[identity] = action
			}

			if owned {
				record.Claims = result.NextOwnership.Records[index].Claims
				record.Claims[result.Compilation.Client] = entry.Resource
				result.NextOwnership.Records[index] = record
			} else {
				result.NextOwnership.Records = append(result.NextOwnership.Records, record)
			}
		}

		// The check above established that each claimed entry still matches its
		// record. The document itself is never OpenLune's to delete.
		for index, record := range ownership.Records {
			if _, used := record.Claims[result.Compilation.Client]; !used || record.Path != name || record.Key == "" || seen[recordIdentity(record)] {
				continue
			}

			if _, exists := document[record.Object].(map[string]any)[record.Key]; !exists {
				delete(result.NextOwnership.Records[index].Claims, result.Compilation.Client)

				continue
			}

			if !result.undeclared(index, record) {
				continue
			}

			removedEntry := artifact.Entry{
				Resource: record.Claims[result.Compilation.Client],
				Path:     record.Path,
				Format:   record.Format,
				Object:   record.Object,
				Key:      record.Key,
			}
			delete(document[record.Object].(map[string]any), record.Key)
			changedEntries = append(changedEntries, removedEntry)

			if !changed {
				changedEntry = removedEntry
			}

			changed = true
		}

		if changed {
			content, err := encodeDocument(document, before.Content, format, changedEntries)
			if err != nil {
				return err
			}

			action := "create"
			if before.Exists {
				action = "update"
			}

			result.Changes = append(result.Changes, Change{
				File: artifact.File{
					Resource: changedEntry.Resource,
					Path:     name,
					Content:  content,
				},
				Before: before,
				After: state.Snapshot{
					Exists:  true,
					Content: content,
				},
				Action: action,
			})
		}
	}

	return nil
}
