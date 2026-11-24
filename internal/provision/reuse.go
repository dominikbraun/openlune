package provision

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// FindRecordPath finds a compatible local installation without changing files.
// A bound installation must remain valid. The returned path may not exist yet.
func FindRecordPath(ctx context.Context, storage string, installation Installation, preferred string) (string, error) {
	defaultPath, err := RecordPath(storage, installation)
	if err != nil {
		return "", err
	}

	declared, err := installation.identityInputs()
	if err != nil {
		return "", err
	}

	matches := func(record launchRecord) bool {
		saved, err := record.Installation.identityInputs()

		return err == nil && bytes.Equal(saved, declared)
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
			return "", installationRecoveryError(defaultPath, err)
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

// installationRecoveryError names the one directory to clear. OpenLune keeps it
// because a failed installation may have left effects worth inspecting.
func installationRecoveryError(recordPath string, err error) error {
	return fmt.Errorf("the tool installation in %s is unusable: %w; to recover, move that one directory elsewhere, or delete it if you do not need to inspect it, then run openlune apply again; do not remove anything else OpenLune stores", filepath.Dir(recordPath), err)
}
