package externalcommand_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/externalcommand"
)

// A command no PATH directory holds is simply not found; a candidate that
// exists but cannot run is named, even when later candidates are missing.
func TestLookupNamesOnlyCandidatesThatExist(t *testing.T) {
	root := t.TempDir()
	searchPath := filepath.Join(root, "bin") + string(os.PathListSeparator) + filepath.Join(root, "other")

	for _, directory := range []string{"bin", "other"} {
		if err := os.Mkdir(filepath.Join(root, directory), 0700); err != nil {
			t.Fatal(err)
		}
	}

	_, err := externalcommand.Lookup(root, "runner", searchPath, ".EXE;.CMD")
	if err == nil || err.Error() != `command "runner" was not found in its effective PATH` {
		t.Fatalf("absent command: %v", err)
	}

	// A directory is never executable. On Windows it takes the first PATHEXT
	// extension, so the later .CMD candidate is the one that is missing.
	candidate := filepath.Join(root, "bin", "runner")
	if runtime.GOOS == "windows" {
		candidate += ".EXE"
	}

	if err := os.Mkdir(candidate, 0700); err != nil {
		t.Fatal(err)
	}

	_, err = externalcommand.Lookup(root, "runner", searchPath, ".EXE;.CMD")
	if err == nil || !strings.Contains(err.Error(), `command "runner" was not found executable in its effective PATH`) || !strings.Contains(err.Error(), candidate+" must be a regular executable file") {
		t.Fatalf("unusable candidate: %v", err)
	}
}
