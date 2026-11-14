package provision

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/dominikbraun/openlune/internal/state"
)

// FindRecordPath finds a compatible local installation without changing files.
// A bound installation takes precedence and must remain valid. Other supported
// records are considered in name order. Unrelated incomplete environments remain
// untouched. The returned default path may not exist yet.
func FindRecordPath(ctx context.Context, storage string, installation Installation, preferred string) (string, error) {
	defaultPath, err := RecordPath(storage, installation)
	if err != nil {
		return "", err
	}

	matches := func(record launchRecord) bool {
		return record.Installation.Platform == installation.Platform && slices.Equal(record.Installation.Recipe.Tools, installation.Recipe.Tools)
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
			return "", installationInspectionError(preferred, err)
		}

		if matches(record) {
			return preferred, nil
		}
	}

	if _, err := os.Lstat(filepath.Dir(defaultPath)); err == nil {
		record, err := loadRecord(ctx, defaultPath)
		if err != nil {
			return "", installationInspectionError(defaultPath, err)
		}

		if !matches(record) {
			return "", fmt.Errorf("installation requirements mismatch at %s", defaultPath)
		}

		return defaultPath, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	entries, err := os.ReadDir(filepath.Join(storage, "installations"))
	if errors.Is(err, os.ErrNotExist) {
		return defaultPath, nil
	}

	if err != nil {
		return "", err
	}

	workspace, err := state.OpenWorkspace(storage)
	if err != nil {
		return "", err
	}
	defer workspace.Close()

	for _, entry := range entries {
		if len(entry.Name()) != 64 || !entry.IsDir() {
			continue
		}

		relativePath := filepath.Join("installations", entry.Name(), "launch.json")
		path := filepath.Join(storage, relativePath)
		observed, err := workspace.Read(filepath.ToSlash(relativePath))
		if err != nil {
			return "", err
		}

		if !observed.Exists {
			continue
		}

		var candidate launchRecord

		if json.Unmarshal(observed.Content, &candidate) != nil || candidate.FormatVersion != 5 || !matches(candidate) {
			continue
		}

		record, err := loadRecord(ctx, path)
		if err != nil {
			return "", installationInspectionError(path, err)
		}

		if matches(record) {
			return path, nil
		}
	}

	return defaultPath, nil
}

// SavedLaunchSpec returns the original literal launch settings for older bindings.
func SavedLaunchSpec(ctx context.Context, recordPath string) (LaunchSpec, error) {
	record, err := loadRecord(ctx, recordPath)
	if err != nil {
		return LaunchSpec{}, err
	}

	return record.Installation.Recipe.clone().Launch, nil
}

// InitializationIdentity identifies the actual installed environment. It preserves
// legacy installation identities and does not depend on acquisition provenance.
func InitializationIdentity(ctx context.Context, recordPath string) (string, error) {
	if _, err := loadRecord(ctx, recordPath); err != nil {
		return "", err
	}

	return filepath.Base(filepath.Dir(recordPath)), nil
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

// installationInspectionError explains recovery for saved installation failures.
// It never applies to a missing command lookup, which explicit apply can prepare.
func installationInspectionError(recordPath string, err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("inspect installation directory %s: %w", filepath.Dir(recordPath), err)
	}

	return installationRecoveryError(recordPath, err)
}

// installationRecoveryError preserves uncertain installation effects for inspection.
func installationRecoveryError(recordPath string, err error) error {
	return fmt.Errorf("inspect installation directory %s: %w; inspect and move only this installation directory aside before running openlune apply again; retain ownership and initialization attempts", filepath.Dir(recordPath), err)
}
