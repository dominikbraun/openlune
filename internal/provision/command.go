package provision

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/dominikbraun/openlune/internal/mise"
	"github.com/dominikbraun/openlune/internal/processenv"
	"github.com/dominikbraun/openlune/internal/state"
)

type commandRecord struct {
	Version    int    `json:"version"`
	Name       string `json:"name"`
	Executable string `json:"executable"`
}

// ErrCommandLookupMissing means no lookup was saved for this command. Missing
// executables and invalid lookup records return other errors and need inspection.
var ErrCommandLookupMissing = errors.New("managed command lookup has not been prepared")

func commandPath(name string) string {
	return "commands/" + digest([]byte(name)) + ".json"
}

// LoadCommand checks a saved command lookup in an installed environment. The
// server's original command needs no extra lookup record. Missing lookup data
// matches ErrCommandLookupMissing. It never acquires mise, runs commands or writes files.
// Overrides are layered over the managed server environment under mise's rules.
func LoadCommand(ctx context.Context, recordPath, name string, overrides map[string]string) (Launch, error) {
	record, err := loadRecord(ctx, recordPath)
	if err != nil {
		return Launch{}, err
	}

	return LoadCommandWithEnvironment(ctx, recordPath, name, record.Installation.Recipe.Launch.Environment, overrides)
}

// LoadCommandWithEnvironment selects a command with current server and initializer
// overrides. Initializer values take precedence over server values.
func LoadCommandWithEnvironment(ctx context.Context, recordPath, name string, serverEnvironment, overrides map[string]string) (Launch, error) {
	if !literalValue(name) || strings.TrimSpace(name) == "" || !safeRelative(name) || strings.ContainsAny(name, `/\`) {
		return Launch{}, fmt.Errorf("managed command must name an installed executable")
	}

	record, err := loadRecord(ctx, recordPath)
	if err != nil {
		return Launch{}, err
	}

	command := record.Command
	if name != record.Installation.Recipe.Launch.Command {
		workspace, err := state.OpenWorkspace(record.Directory)
		if err != nil {
			return Launch{}, err
		}
		defer workspace.Close()

		observed, err := workspace.Read(commandPath(name))
		if err != nil {
			return Launch{}, err
		}

		if !observed.Exists {
			return Launch{}, fmt.Errorf("managed command %s: %w", name, ErrCommandLookupMissing)
		}

		var saved commandRecord

		if err := state.DecodeJSON(observed.Content, &saved); err != nil {
			return Launch{}, fmt.Errorf("decode %s: %w", filepath.Join(record.Directory, commandPath(name)), err)
		}

		if saved.Version != 1 || saved.Name != name {
			return Launch{}, fmt.Errorf("decode %s: invalid managed command lookup for %s", filepath.Join(record.Directory, commandPath(name)), name)
		}

		command = saved.Executable
	}

	roots, err := record.installationRoots()
	if err != nil {
		return Launch{}, err
	}

	if err := installedExecutable(roots, command); err != nil {
		return Launch{}, err
	}

	if err := mise.ValidateEnvironment(serverEnvironment); err != nil {
		return Launch{}, fmt.Errorf("launch %w", err)
	}

	if err := mise.ValidateEnvironment(overrides); err != nil {
		return Launch{}, fmt.Errorf("launch %w", err)
	}

	values := processenv.Values(serverEnvironment, overrides)

	environment, err := mise.LaunchEnvironment(record.Directory, record.Home, record.MiseEnvironment, values)
	if err != nil {
		return Launch{}, err
	}

	if err := validateRuntimeDirectories(record.Directory, environment); err != nil {
		return Launch{}, err
	}

	return Launch{
		Command:     command,
		Environment: environment,
	}, nil
}

// PrepareCommand asks mise for a different installed command and saves its
// checked absolute path for offline planning. Only explicit apply calls this.
// It does not install tools or execute the selected command. Existing records
// are checked and reused without acquiring mise.
func (service *Service) PrepareCommand(ctx context.Context, recordPath, name string) error {
	storageDirectory, err := filepath.EvalSymlinks(service.storageDirectory)
	if err != nil {
		return err
	}

	if filepath.Dir(filepath.Dir(filepath.Dir(recordPath))) != storageDirectory {
		return fmt.Errorf("command lookup must use this service's private installation storage")
	}

	if _, err := LoadCommand(ctx, recordPath, name, nil); err == nil {
		return nil
	} else if !errors.Is(err, ErrCommandLookupMissing) {
		return err
	}

	record, err := loadRecord(ctx, recordPath)
	if err != nil {
		return err
	}

	command, err := service.client.Which(ctx, record.Directory, record.Home, record.Installation.Recipe.Tools, name)
	if err != nil {
		return err
	}

	roots, err := record.installationRoots()
	if err != nil {
		return err
	}

	if err := installedExecutable(roots, command); err != nil {
		return err
	}

	content, err := json.MarshalIndent(commandRecord{
		Version:    1,
		Name:       name,
		Executable: command,
	}, "", "  ")
	if err != nil {
		return err
	}

	workspace, err := state.OpenWorkspace(record.Directory)
	if err != nil {
		return err
	}
	defer workspace.Close()

	if err := ctx.Err(); err != nil {
		return err
	}

	return workspace.Replace(commandPath(name), state.Snapshot{}, content, 0600)
}
