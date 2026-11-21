package mise

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/dominikbraun/openlune/internal/state"
)

// ToolInstallation records a tool installed by mise. Path is relative to the
// private environment. OpenLune preserves ResolvedVersion without interpreting it.
type ToolInstallation struct {
	Tool            string `json:"tool"`
	ResolvedVersion string `json:"version"`
	Path            string `json:"path"`
}

// Discovery contains mise's reported installations, command and environment
// changes. Paths in Installations and Requirements are relative to the private
// environment. Command is absolute. Callers own all returned slices and maps.
type Discovery struct {
	Installations []ToolInstallation
	Requirements  map[string]string
	Command       string
	Environment   map[string]string
}

// Query mise with the same configuration used for installation.
// Passing tool versions here can select a different installation or download tools.
func (client *Client) discover(ctx context.Context, executable, directory, home string, tools []ToolRequirement, commandName string) (Discovery, error) {
	content, err := client.run(ctx, executable, directory, home, nil, "ls", "--json")
	if err != nil {
		return Discovery{}, fmt.Errorf("discover managed installations: %w", err)
	}

	installations, err := decodeInstallations(directory, content)
	if err != nil {
		return Discovery{}, err
	}

	record := Discovery{
		Installations: installations,
		Requirements:  make(map[string]string),
	}

	for _, requirement := range tools {
		output, err := client.run(ctx, executable, directory, home, nil, "where", requirement.Tool)
		if err != nil {
			return Discovery{}, fmt.Errorf("locate required tool %s: %w", requirement.Tool, err)
		}

		name, err := installationPath(directory, strings.TrimSpace(string(output)))
		if err != nil {
			return Discovery{}, err
		}

		record.Requirements[requirement.Tool] = name
	}

	command, err := client.run(ctx, executable, directory, home, nil, "which", commandName)
	if err != nil {
		return Discovery{}, fmt.Errorf("discover executable: %w", err)
	}

	record.Command = strings.TrimSpace(string(command))
	if filepath.IsAbs(record.Command) {
		record.Command = filepath.Clean(record.Command)
	}
	content, err = client.run(ctx, executable, directory, home, nil, "env", "--json")
	if err != nil {
		return Discovery{}, fmt.Errorf("discover launch environment: %w", err)
	}

	if err := state.DecodeJSON(content, &record.Environment); err != nil {
		return Discovery{}, fmt.Errorf("decode mise environment: %w", err)
	}

	if _, err := InstallationPaths(record.Installations, record.Requirements, tools); err != nil {
		return Discovery{}, err
	}

	if _, err := LaunchEnvironment(directory, home, record.Environment, nil); err != nil {
		return Discovery{}, err
	}

	return record, nil
}

func installationPath(directory, name string) (string, error) {
	if !filepath.IsAbs(name) || filepath.Clean(name) != filepath.FromSlash(name) {
		return "", fmt.Errorf("mise installation path must be absolute and clean: %q", name)
	}

	relative, err := filepath.Rel(directory, name)
	if err != nil || !safeRelative(relative) {
		return "", fmt.Errorf("mise installation %s must stay beneath private data storage", name)
	}

	saved := filepath.ToSlash(relative)
	if runtime.GOOS == "windows" && len(saved) >= len("data/") && strings.EqualFold(saved[:len("data/")], "data/") {
		saved = "data/" + saved[len("data/"):]
	}

	if !strings.HasPrefix(saved, "data/") {
		return "", fmt.Errorf("mise installation %s must stay beneath private data storage", name)
	}

	return saved, nil
}

func decodeInstallations(directory string, content []byte) ([]ToolInstallation, error) {
	var tools map[string][]struct {
		Version     string `json:"version"`
		InstallPath string `json:"install_path"`
		Installed   bool   `json:"installed"`
		Active      bool   `json:"active"`
	}

	// Read only the fields we need. Mise may include other fields for specific
	// backends or add fields in later releases.
	if err := json.Unmarshal(content, &tools); err != nil {
		return nil, fmt.Errorf("decode mise installations: %w", err)
	}

	var installations []ToolInstallation

	for tool, versions := range tools {
		for _, version := range versions {
			if !version.Installed {
				if version.Active {
					return nil, fmt.Errorf("mise reports required %s@%s as not installed", tool, version.Version)
				}

				continue
			}

			name, err := installationPath(directory, version.InstallPath)
			if err != nil {
				return nil, err
			}

			installations = append(installations, ToolInstallation{
				Tool:            tool,
				ResolvedVersion: version.Version,
				Path:            name,
			})
		}
	}

	slices.SortFunc(installations, func(left, right ToolInstallation) int {
		return strings.Compare(installationKey(left), installationKey(right))
	})

	return installations, nil
}

func installationKey(installation ToolInstallation) string {
	return installation.Tool + "\x00" + installation.ResolvedVersion + "\x00" + installation.Path
}

// InstallationPaths checks the saved installations and the tools mapped to them.
// Several tool names or versions may share a directory. Check each directory once.
func InstallationPaths(installations []ToolInstallation, requirements map[string]string, tools []ToolRequirement) ([]string, error) {
	paths := make([]string, 0, len(installations))
	previous := ""

	for _, installation := range installations {
		key := installationKey(installation)
		if !literalValue(installation.Tool) || strings.TrimSpace(installation.Tool) == "" || !literalValue(installation.ResolvedVersion) || strings.TrimSpace(installation.ResolvedVersion) == "" || key <= previous || !savedRelative(installation.Path) || !strings.HasPrefix(installation.Path, "data/") {
			return nil, fmt.Errorf("invalid or duplicate applied tool installation %q", installation.Tool)
		}

		previous = key
		paths = append(paths, installation.Path)
	}

	slices.Sort(paths)
	paths = slices.Compact(paths)
	if len(paths) == 0 || len(requirements) != len(tools) {
		return nil, fmt.Errorf("applied tool installations or requirement bindings are incomplete")
	}

	for _, requirement := range tools {
		if !slices.ContainsFunc(paths, func(name string) bool {
			if runtime.GOOS == "windows" {
				return strings.EqualFold(name, requirements[requirement.Tool])
			}

			return name == requirements[requirement.Tool]
		}) {
			return nil, fmt.Errorf("required tool %s has no applied installation", requirement.Tool)
		}
	}

	return paths, nil
}
