// Package manifest finds and validates the manifest and reads its source files.
// It keeps sources within the manifest directory. Loading does not select a
// client or execute configuration.
package manifest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

const DefaultPath = "openlune/manifest.yaml"

type Request struct {
	RepositoryRoot string
	// An empty Path requests DefaultPath. Source paths resolve relative to
	// the selected manifest, not the process's working directory.
	Path string
}

// Manifest contains validated declarations and loaded instruction and skill sources,
// including settings for all declared clients. Path is repository-relative.
// Resolve returns the selected client's settings.
type Manifest struct {
	Path    string
	setup   spec.Setup
	clients map[string]map[client.ID]agentSettings
	commit  []client.ID
}

type agentSettings struct {
	NativeTools  []string          `yaml:"nativeTools"`
	Capabilities []spec.Capability `yaml:"capabilities"`
	Model        *string           `yaml:"model"`
	Effort       *string           `yaml:"effort"`
}

type Loader interface {
	Load(context.Context, Request) (Manifest, error)
}

type FileLoader struct{}

var _ Loader = FileLoader{}

// Load reads only the supplied repository and returns no partial manifest on
// failure. Source reads are rooted at the selected manifest directory.
func (FileLoader) Load(ctx context.Context, req Request) (Manifest, error) {
	if err := ctx.Err(); err != nil {
		return Manifest{}, err
	}

	if req.RepositoryRoot == "" {
		return Manifest{}, fmt.Errorf("load manifest: RepositoryRoot is required")
	}

	manifestPath := req.Path

	if manifestPath == "" {
		manifestPath = DefaultPath
	}

	manifestPath, err := NormalizePath(manifestPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("manifest path %q: %w", req.Path, err)
	}

	repository, err := os.OpenRoot(req.RepositoryRoot)
	if err != nil {
		return Manifest{}, fmt.Errorf("open repository %q: %w", req.RepositoryRoot, err)
	}
	defer repository.Close()

	// Pin the directory rather than checking a path and later reading it
	// through an unrestricted filesystem operation.
	directory, err := repository.OpenRoot(path.Dir(manifestPath))
	if errors.Is(err, fs.ErrNotExist) {
		return Manifest{}, missingOrInsideFile(repository, manifestPath, req.RepositoryRoot)
	}
	if err != nil {
		return Manifest{}, fmt.Errorf("manifest %q: open directory: %w", manifestPath, err)
	}
	defer directory.Close()

	manifestName := path.Base(manifestPath)
	content, err := readRegular(directory, manifestName)
	if errors.Is(err, fs.ErrNotExist) {
		return Manifest{}, Missing(manifestPath, req.RepositoryRoot)
	}
	if err != nil {
		return Manifest{}, fmt.Errorf("manifest %q: %w", manifestPath, err)
	}

	document, err := decode(content, manifestPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("manifest %q: %w", manifestPath, err)
	}

	loadSource := func(source *spec.Source, field string) error {
		if err := ctx.Err(); err != nil {
			return err
		}

		content, err := readRegular(directory, source.Path)
		if err != nil {
			return fmt.Errorf("manifest %q: %s (%q): %w", manifestPath, field, source.Path, err)
		}

		text := strings.TrimSpace(strings.TrimPrefix(string(content), "\ufeff"))

		if !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0 || text == "" {
			return fmt.Errorf("manifest %q: %s (%q): source must contain nonblank UTF-8 text without NUL bytes", manifestPath, field, source.Path)
		}

		// A committing repository renders the same files from every checkout
		// of a commit, whichever line endings Git gave its sources there.
		if document.commit != nil {
			content = bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n"))
		}

		source.Content = content

		return nil
	}

	for _, id := range slices.Sorted(maps.Keys(document.setup.Instructions)) {
		instructions := document.setup.Instructions[id]

		if err := loadSource(&instructions.Source, "instructions."+id+".source"); err != nil {
			return Manifest{}, err
		}

		document.setup.Instructions[id] = instructions
	}

	for _, id := range slices.Sorted(maps.Keys(document.setup.Agents)) {
		agent := document.setup.Agents[id]
		field := "agents." + id + ".instructions"

		if err := loadSource(&agent.Instructions, field); err != nil {
			return Manifest{}, err
		}

		document.setup.Agents[id] = agent
	}

	names := make(map[string]string)

	for _, id := range slices.Sorted(maps.Keys(document.setup.Skills)) {
		skill := document.setup.Skills[id]
		loaded, err := loadSkill(ctx, directory, skill.Source.Path)
		if err != nil {
			return Manifest{}, fmt.Errorf("manifest %q: skills.%s.source (%q): %w", manifestPath, id, skill.Source.Path, err)
		}

		if previous, exists := names[loaded.Metadata.Name]; exists {
			return Manifest{}, fmt.Errorf("manifest %q: skills.%s: duplicate native name %q, also used by skills.%s", manifestPath, id, loaded.Metadata.Name, previous)
		}

		names[loaded.Metadata.Name] = id
		document.setup.Skills[id] = loaded
	}

	if err := ctx.Err(); err != nil {
		return Manifest{}, err
	}

	return document, nil
}

// Resolve returns a setup using only the selected client's settings. A nil model
// or effort inherits that client's session defaults.
//
// The resource maps are new, so the caller may add, replace or remove entries.
// Nested slices, maps, source bytes and setting pointers are shared with the
// manifest and every other resolution and must not be changed.
func (m Manifest) Resolve(id client.ID) (spec.Setup, error) {
	if !id.Valid() {
		return spec.Setup{}, fmt.Errorf("resolve manifest %q: unknown client %q", m.Path, id)
	}

	if m.Path == "" {
		return spec.Setup{}, fmt.Errorf("resolve manifest: manifest has not been loaded")
	}

	setup := spec.Setup{Agents: make(map[string]spec.Agent, len(m.setup.Agents))}

	if len(m.setup.Instructions) != 0 {
		setup.Instructions = maps.Clone(m.setup.Instructions)
	}

	for agentID, agent := range m.setup.Agents {
		settings := m.clients[agentID][id]

		if settings.Capabilities != nil {
			agent.Capabilities = settings.Capabilities
		}

		agent.NativeTools = settings.NativeTools
		agent.Model = settings.Model
		if settings.Effort != nil {
			agent.Effort = settings.Effort
			agent.EffortIsDefault = false
		}
		setup.Agents[agentID] = agent
	}

	if len(m.setup.Skills) != 0 {
		setup.Skills = maps.Clone(m.setup.Skills)
	}

	if len(m.setup.MCP) != 0 {
		setup.MCP = maps.Clone(m.setup.MCP)
	}

	return setup, nil
}

// Committed lists the clients whose generated outputs the repository commits,
// in declared order. Nil means the manifest omits commit: nothing is committed.
func (m Manifest) Committed() []client.ID {
	return slices.Clone(m.commit)
}

// NormalizePath checks and cleans a manifest or source path without reading files.
// The result is relative to its root. Loading separately checks containment and
// symlinks when accessing the path.
func NormalizePath(value string) (string, error) {
	cleaned, err := normalizeRelativePath(value)
	if err != nil {
		return "", err
	}

	if cleaned == "." {
		return "", fmt.Errorf("expected a file path")
	}

	return cleaned, nil
}

// normalizeRelativePath also allows the root directory itself for skill sources.
// File paths still use NormalizePath, which rejects that directory result.
func normalizeRelativePath(value string) (string, error) {
	value = filepath.ToSlash(value)

	if value == "" || strings.HasPrefix(value, "/") || strings.ContainsAny(value, "\\:\x00") {
		return "", fmt.Errorf("expected a relative path without absolute, drive, backslash, or NUL syntax")
	}

	for _, component := range strings.Split(value, "/") {
		if component == ".." {
			return "", fmt.Errorf("parent path components are forbidden")
		}
	}

	return path.Clean(value), nil
}

// Missing reports a manifest that is not in the repository, which usually
// means the wrong directory or a mistyped path.
func Missing(manifestPath, repositoryRoot string) error {
	return fmt.Errorf("manifest %q does not exist in %s; create it, or check the manifest path and project directory", manifestPath, repositoryRoot)
}

// missingOrInsideFile reports a manifest whose directory could not be opened.
// Windows reports a path that descends through a regular file as not existing,
// so the nearest existing ancestor decides whether the manifest is missing or
// the path is wrong.
func missingOrInsideFile(repository *os.Root, manifestPath, repositoryRoot string) error {
	for ancestor := path.Dir(manifestPath); ancestor != "."; ancestor = path.Dir(ancestor) {
		info, err := repository.Stat(ancestor)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("manifest %q: %w", manifestPath, err)
		}

		if !info.IsDir() {
			return fmt.Errorf("manifest %q: %q is not a directory", manifestPath, ancestor)
		}

		break
	}

	return Missing(manifestPath, repositoryRoot)
}

func readRegular(root *os.Root, name string) ([]byte, error) {
	info, err := root.Stat(name)
	if err != nil {
		return nil, err
	}

	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%q must be a regular file", name)
	}

	return root.ReadFile(name)
}
