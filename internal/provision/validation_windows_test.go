package provision

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestWindowsRuntimeRootsAndScratchOverrides(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "cache")
	environment := []string{
		"APPDATA=" + filepath.Join(root, "config"),
		"LOCALAPPDATA=" + filepath.Join(root, "data"),
		"TEMP=" + cache,
		"TMP=" + cache,
	}
	if err := validateRuntimeDirectories(root, environment); err != nil {
		t.Fatalf("missing preparation roots prevented saved launch: %v", err)
	}

	if err := os.WriteFile(cache, []byte("not a runtime directory"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := validateRuntimeDirectories(root, environment); err == nil {
		t.Fatal("default scratch directory accepted a regular file")
	}

	custom := t.TempDir()
	environment[2] = "TEMP=" + custom
	if err := validateRuntimeDirectories(root, environment); err == nil {
		t.Fatal("TMP still references the invalid private root")
	}

	environment[3] = "TMP=" + custom
	if err := validateRuntimeDirectories(root, environment); err != nil {
		t.Fatalf("unused private cache prevented explicit scratch choice: %v", err)
	}

	t.Run("profile redirect", func(t *testing.T) {
		if err := os.Symlink(t.TempDir(), filepath.Join(root, "config")); err != nil {
			if errors.Is(err, syscall.Errno(1314)) {
				t.Skip("symlink creation requires Windows Developer Mode or privilege")
			}

			t.Fatal(err)
		}

		if err := validateRuntimeDirectories(root, environment); err == nil {
			t.Fatal("APPDATA redirect changed the private runtime context")
		}
	})
}

func TestWindowsManagedPathBoundaries(t *testing.T) {
	root := t.TempDir()
	installation := filepath.Join(root, "data", "installs", "tool", "version")
	bin := filepath.Join(installation, "nested", "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(bin, "server.exe")
	if err := os.WriteFile(executable, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	roots := []string{installation}
	if err := installedExecutable(roots, executable); err != nil {
		t.Fatal(err)
	}

	if err := validateLaunchPath(bin, roots); err != nil {
		t.Fatal(err)
	}

	if err := validateLaunchPath(filepath.ToSlash(bin), roots); err != nil {
		t.Fatalf("native alternate separator rejected: %v", err)
	}

	if !pathWithin(strings.ToUpper(installation), executable) {
		t.Fatal("Windows case alias rejected")
	}

	for _, outside := range []string{root, filepath.Join(root, "sibling"), `\\server\share\outside`} {
		if pathWithin(installation, outside) {
			t.Errorf("outside path accepted: %s", outside)
		}
	}

	if err := validateLaunchPath(bin+";", roots); err == nil {
		t.Fatal("empty PATH entry accepted")
	}

	if err := validateLaunchPath(root, roots); err == nil {
		t.Fatal("unmanaged PATH directory accepted")
	}
}
