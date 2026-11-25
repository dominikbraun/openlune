package manifest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/dominikbraun/openlune/internal/spec"
)

const skillFilename = "SKILL.md"

// loadSkill reads a directory within the manifest boundary, then uses that
// directory as the boundary for every tree entry, including symlink targets.
func loadSkill(ctx context.Context, directory *os.Root, sourcePath string) (spec.Skill, error) {
	root, err := directory.OpenRoot(sourcePath)
	if err != nil {
		return spec.Skill{}, fmt.Errorf("open skill directory: %w", err)
	}
	defer root.Close()

	skill := spec.Skill{Source: spec.SkillSource{Path: sourcePath}}

	if err := readSkillTree(ctx, root, ".", nil, &skill.Source.Files); err != nil {
		return spec.Skill{}, err
	}

	slices.SortFunc(skill.Source.Files, func(left, right spec.SkillFile) int {
		return strings.Compare(left.Path, right.Path)
	})

	for _, file := range skill.Source.Files {
		if file.Path != skillFilename {
			continue
		}

		metadata, err := skillMetadata(file.Content)
		if err != nil {
			return spec.Skill{}, fmt.Errorf("%s: %w", skillFilename, err)
		}

		skill.Metadata = metadata

		return skill, nil
	}

	return spec.Skill{}, fmt.Errorf("%s: required regular file is missing", skillFilename)
}

// readSkillTree snapshots skill instructions and supporting files, recording
// their relative paths, bytes and owner-execute bits without executing them.
// It follows links within root and copies files at each link's logical path.
// Ancestors detect directory cycles without rejecting independent aliases.
func readSkillTree(ctx context.Context, root *os.Root, name string, ancestors []fs.FileInfo, files *[]spec.SkillFile) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	info, err := root.Stat(name)
	if err != nil {
		return fmt.Errorf("%q: inspect skill entry: %w", name, err)
	}

	// Check before opening so a FIFO or device cannot block a source read.
	if !info.IsDir() && !info.Mode().IsRegular() {
		return fmt.Errorf("%q: skill entries must be regular files or directories", name)
	}

	file, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("%q: open skill entry: %w", name, err)
	}
	defer file.Close()

	info, err = file.Stat()
	if err != nil {
		return fmt.Errorf("%q: inspect opened skill entry: %w", name, err)
	}

	if info.Mode().IsRegular() {
		content, err := io.ReadAll(file)
		if err != nil {
			return fmt.Errorf("%q: read skill file: %w", name, err)
		}

		*files = append(*files, spec.SkillFile{
			Path:       name,
			Content:    content,
			Executable: info.Mode()&0100 != 0,
		})

		return nil
	}

	if !info.IsDir() {
		return fmt.Errorf("%q: skill entries must be regular files or directories", name)
	}

	for _, ancestor := range ancestors {
		if os.SameFile(info, ancestor) {
			return fmt.Errorf("%q: skill directory symlink cycle", name)
		}
	}

	entries, err := file.ReadDir(-1)
	if err != nil {
		return fmt.Errorf("%q: list skill directory: %w", name, err)
	}

	slices.SortFunc(entries, func(left, right fs.DirEntry) int {
		return strings.Compare(left.Name(), right.Name())
	})
	ancestors = append(ancestors, info)

	for _, entry := range entries {
		entryPath := path.Join(name, entry.Name())

		if _, err := NormalizePath(entryPath); err != nil {
			return fmt.Errorf("%q: skill entry path: %w", entryPath, err)
		}

		if err := readSkillTree(ctx, root, entryPath, ancestors, files); err != nil {
			return err
		}
	}

	return nil
}

// skillMetadata interprets frontmatter without changing the source bytes. The
// body is client content; OpenLune does not expand or evaluate it.
func skillMetadata(content []byte) (spec.SkillMetadata, error) {
	if !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0 {
		return spec.SkillMetadata{}, fmt.Errorf("expected UTF-8 text without NUL bytes")
	}

	line, remaining, found := bytes.Cut(content, []byte("\n"))

	if !found || string(bytes.TrimSuffix(line, []byte("\r"))) != "---" {
		return spec.SkillMetadata{}, fmt.Errorf("expected YAML frontmatter starting with --- on the first line")
	}

	frontmatter := remaining

	for {
		line, next, found := bytes.Cut(remaining, []byte("\n"))

		if string(bytes.TrimSuffix(line, []byte("\r"))) == "---" {
			frontmatter = frontmatter[:len(frontmatter)-len(remaining)]

			break
		}

		if !found {
			return spec.SkillMetadata{}, fmt.Errorf("YAML frontmatter is missing its closing --- line")
		}

		remaining = next
	}

	decoder := yaml.NewDecoder(bytes.NewReader(frontmatter))
	decoder.KnownFields(true)
	var metadata spec.SkillMetadata

	if err := decoder.Decode(&metadata); err != nil {
		// Claude Code also accepts a list here; the shared format does not.
		var shape struct {
			AllowedTools yaml.Node `yaml:"allowed-tools"`
		}

		if yaml.Unmarshal(frontmatter, &shape) == nil && shape.AllowedTools.Kind != 0 && shape.AllowedTools.Kind != yaml.ScalarNode {
			return spec.SkillMetadata{}, fmt.Errorf("allowed-tools: expected one space-separated string such as \"Read Grep\", not a YAML list or mapping")
		}

		return spec.SkillMetadata{}, fmt.Errorf("decode skill metadata (only name, description, license, compatibility, allowed-tools and metadata are implemented): %w", err)
	}

	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		if err != nil {
			return spec.SkillMetadata{}, fmt.Errorf("trailing skill metadata YAML: %w", err)
		}

		return spec.SkillMetadata{}, fmt.Errorf("expected exactly one skill metadata YAML document")
	}

	if err := spec.ValidateNativeName(metadata.Name); err != nil {
		return spec.SkillMetadata{}, fmt.Errorf("name: %w", err)
	}

	if err := nonblank(metadata.Description, "description"); err != nil {
		return spec.SkillMetadata{}, err
	}

	values := map[string]string{
		"name":        metadata.Name,
		"description": metadata.Description,
	}

	if metadata.License != nil {
		values["license"] = *metadata.License
	}

	if metadata.Compatibility != nil {
		values["compatibility"] = *metadata.Compatibility
	}

	if metadata.AllowedTools != nil {
		values["allowed-tools"] = *metadata.AllowedTools
	}

	for _, field := range slices.Sorted(maps.Keys(values)) {
		if !utf8.ValidString(values[field]) || strings.ContainsRune(values[field], 0) {
			return spec.SkillMetadata{}, fmt.Errorf("%s: expected UTF-8 text without NUL", field)
		}
	}

	for _, key := range slices.Sorted(maps.Keys(metadata.Metadata)) {
		value := metadata.Metadata[key]

		if !utf8.ValidString(key) || !utf8.ValidString(value) || strings.ContainsRune(key, 0) || strings.ContainsRune(value, 0) {
			return spec.SkillMetadata{}, fmt.Errorf("metadata[%q]: expected UTF-8 keys and values without NUL", key)
		}
	}

	return metadata, nil
}
