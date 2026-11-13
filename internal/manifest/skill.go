package manifest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/dominikbraun/openlune/internal/spec"
)

type skillMetadataDeclaration struct {
	Name          string            `yaml:"name"`
	Description   string            `yaml:"description"`
	License       *string           `yaml:"license"`
	Compatibility *string           `yaml:"compatibility"`
	Properties    map[string]string `yaml:"metadata"`
}

// loadSkill reads a directory snapshot without executing content. The manifest
// directory contains the source root; the source root contains every tree read.
func loadSkill(ctx context.Context, directory *os.Root, sourcePath string) (spec.Skill, error) {
	root, err := directory.OpenRoot(sourcePath)
	if err != nil {
		return spec.Skill{}, fmt.Errorf("open skill directory: %w", err)
	}
	defer root.Close()

	var files []spec.SkillFile

	if err := readSkillTree(ctx, root, ".", nil, &files); err != nil {
		return spec.Skill{}, err
	}

	slices.SortFunc(files, func(left, right spec.SkillFile) int {
		return strings.Compare(left.Path, right.Path)
	})

	for _, file := range files {
		if file.Path != "SKILL.md" {
			continue
		}

		metadata, err := decodeSkillMetadata(file.Content)
		if err != nil {
			return spec.Skill{}, fmt.Errorf("SKILL.md: %w", err)
		}

		return spec.Skill{
			Source: spec.SkillSource{
				Path:  sourcePath,
				Files: files,
			},
			Metadata: metadata,
		}, nil
	}

	return spec.Skill{}, fmt.Errorf("missing required root SKILL.md")
}

func readSkillTree(ctx context.Context, root *os.Root, name string, ancestors []os.FileInfo, files *[]spec.SkillFile) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	info, err := root.Stat(name)
	if err != nil {
		return fmt.Errorf("inspect skill path %q: %w", name, err)
	}

	if !info.IsDir() && !info.Mode().IsRegular() {
		return fmt.Errorf("skill path %q: expected a regular file or directory", name)
	}

	for _, ancestor := range ancestors {
		if info.IsDir() && os.SameFile(info, ancestor) {
			return fmt.Errorf("skill path %q: directory symlink cycle", name)
		}
	}

	file, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("open skill path %q: %w", name, err)
	}
	defer file.Close()

	openedInfo, err := file.Stat()
	if err != nil {
		return fmt.Errorf("inspect opened skill path %q: %w", name, err)
	}

	if !os.SameFile(info, openedInfo) {
		return fmt.Errorf("skill path %q changed while loading; load again", name)
	}

	if info.IsDir() {
		entries, err := file.ReadDir(-1)
		if err != nil {
			return fmt.Errorf("read skill directory %q: %w", name, err)
		}

		slices.SortFunc(entries, func(left, right os.DirEntry) int {
			return strings.Compare(left.Name(), right.Name())
		})

		ancestors = append(ancestors, info)

		for _, entry := range entries {
			child := path.Join(name, entry.Name())
			if _, err := NormalizePath(child); err != nil {
				return fmt.Errorf("skill path %q: %w", child, err)
			}

			if err := readSkillTree(ctx, root, child, ancestors, files); err != nil {
				return err
			}
		}

		return nil
	}

	content, err := io.ReadAll(file)
	if err != nil {
		return fmt.Errorf("read skill file %q: %w", name, err)
	}

	*files = append(*files, spec.SkillFile{
		Path:       name,
		Content:    content,
		Executable: info.Mode().Perm()&0111 != 0,
	})

	return nil
}

func decodeSkillMetadata(content []byte) (spec.SkillMetadata, error) {
	if !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0 {
		return spec.SkillMetadata{}, fmt.Errorf("expected UTF-8 text without NUL bytes")
	}

	lines := bytes.SplitAfter(content, []byte("\n"))
	lineText := func(line []byte) string {
		return strings.TrimSuffix(strings.TrimSuffix(string(line), "\n"), "\r")
	}

	if lineText(lines[0]) != "---" {
		return spec.SkillMetadata{}, fmt.Errorf("expected YAML frontmatter starting with --- on the first line")
	}

	closing := 1

	for closing < len(lines) && lineText(lines[closing]) != "---" {
		closing++
	}

	if closing == len(lines) {
		return spec.SkillMetadata{}, fmt.Errorf("missing closing --- for YAML frontmatter")
	}

	reader := yaml.NewDecoder(bytes.NewReader(bytes.Join(lines[1:closing], nil)))
	reader.KnownFields(true)
	var metadata skillMetadataDeclaration

	if err := reader.Decode(&metadata); err != nil {
		return spec.SkillMetadata{}, fmt.Errorf("decode frontmatter (only name, description, license, compatibility and metadata are implemented): %w", err)
	}

	if err := reader.Decode(new(any)); !errors.Is(err, io.EOF) {
		if err != nil {
			return spec.SkillMetadata{}, fmt.Errorf("trailing frontmatter YAML: %w", err)
		}

		return spec.SkillMetadata{}, fmt.Errorf("expected exactly one frontmatter mapping")
	}

	if err := spec.ValidateNativeName(metadata.Name); err != nil {
		return spec.SkillMetadata{}, fmt.Errorf("name: %w", err)
	}

	if err := nonblank(metadata.Description, "description"); err != nil {
		return spec.SkillMetadata{}, err
	}

	if utf8.RuneCountInString(metadata.Description) > 1024 {
		return spec.SkillMetadata{}, fmt.Errorf("description: expected at most 1024 characters")
	}

	values := []string{metadata.Description}

	for _, value := range []*string{metadata.License, metadata.Compatibility} {
		if value != nil {
			values = append(values, *value)
		}
	}

	for key, value := range metadata.Properties {
		values = append(values, key, value)
	}

	for _, value := range values {
		if strings.ContainsRune(value, 0) {
			return spec.SkillMetadata{}, fmt.Errorf("metadata strings must not contain NUL bytes")
		}
	}

	if metadata.Compatibility != nil {
		if err := nonblank(*metadata.Compatibility, "compatibility"); err != nil {
			return spec.SkillMetadata{}, err
		}

		if utf8.RuneCountInString(*metadata.Compatibility) > 500 {
			return spec.SkillMetadata{}, fmt.Errorf("compatibility: expected at most 500 characters")
		}
	}

	return spec.SkillMetadata{
		Name:          metadata.Name,
		Description:   metadata.Description,
		License:       metadata.License,
		Compatibility: metadata.Compatibility,
		Properties:    metadata.Properties,
	}, nil
}
