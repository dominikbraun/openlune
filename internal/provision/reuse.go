package provision

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/dominikbraun/openlune/internal/spec"
)

// FindRecordPath finds a compatible local installation without changing files.
// A bound installation must remain valid. The returned path may not exist yet.
func FindRecordPath(ctx context.Context, storage string, installation Installation, preferred string) (string, error) {
	defaultPath, err := RecordPath(storage, installation)
	if err != nil {
		return "", err
	}

	matches := func(record launchRecord) bool {
		saved, declared := record.Installation.Recipe, installation.Recipe

		return record.Installation.Platform == installation.Platform &&
			slices.Equal(saved.Tools, declared.Tools) &&
			maps.Equal(saved.Environment, declared.Environment) &&
			maps.EqualFunc(saved.EnvironmentFrom, declared.EnvironmentFrom, slices.Equal[spec.EnvironmentSources])
	}

	if preferred != "" {
		if _, err := os.Lstat(filepath.Dir(preferred)); errors.Is(err, os.ErrNotExist) {
			preferred = ""
		} else if err != nil {
			return "", err
		}
	}

	if preferred != "" {
		record, err := loadRecord(ctx, preferred)
		if err != nil {
			return "", err
		}

		if matches(record) {
			return preferred, nil
		}
	}

	if _, err := os.Lstat(filepath.Dir(defaultPath)); err == nil {
		record, err := loadRecord(ctx, defaultPath)
		if err != nil {
			return "", err
		}

		if !matches(record) {
			return "", fmt.Errorf("installation requirements mismatch at %s", defaultPath)
		}

		return defaultPath, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	return defaultPath, nil
}

// LoadLaunchSpec checks a server's literal settings against an installed environment.
// A missing command lookup needs explicit preparation; it never runs mise.
func LoadLaunchSpec(ctx context.Context, recordPath string, spec LaunchSpec) (Launch, error) {
	if err := spec.Validate(); err != nil {
		return Launch{}, err
	}

	launch, err := LoadCommandWithEnvironment(ctx, recordPath, spec.Command, spec.Environment, nil)
	if err != nil {
		return Launch{}, err
	}

	launch.Arguments = slices.Clone(spec.Arguments)

	return launch, nil
}

// CheckInstallation checks saved metadata and runtime environment paths without
// requiring the original command when another server selects a different one.
func CheckInstallation(ctx context.Context, recordPath string) error {
	_, err := loadRecord(ctx, recordPath)

	return err
}

// installationRecoveryError preserves uncertain installation effects for inspection.
func installationRecoveryError(recordPath string, err error) error {
	return fmt.Errorf("inspect installation directory %s: %w; inspect and move only this installation directory aside before running openlune apply again; retain ownership and initialization attempts", filepath.Dir(recordPath), err)
}
