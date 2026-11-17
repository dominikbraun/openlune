//go:build !windows

package externalcommand_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dominikbraun/openlune/internal/externalcommand"
)

func TestLookupEffectivePath(t *testing.T) {
	root := t.TempDir()
	for _, directory := range []string{"bin", "other"} {
		if err := os.Mkdir(filepath.Join(root, directory), 0700); err != nil {
			t.Fatal(err)
		}
	}

	command := filepath.Join(root, "bin", "indexer")
	if err := os.WriteFile(command, []byte("not executed"), 0700); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"bin", "other:bin", ":bin", filepath.Join(root, "bin"), filepath.Join(root, "other") + ":" + filepath.Join(root, "bin")} {
		found, err := externalcommand.Lookup(root, "indexer", path, "")
		if err != nil || found != command {
			t.Fatalf("lookup in %q = %q, %v", path, found, err)
		}
	}

	found, err := externalcommand.Lookup(root, command, "", "")
	if err != nil || found != command {
		t.Fatalf("absolute command consulted PATH: %q, %v", found, err)
	}

	if _, err := externalcommand.Lookup(root, "indexer", "", ""); err == nil || !strings.Contains(err.Error(), "effective PATH") {
		t.Fatalf("empty PATH looked up a command: %v", err)
	}

	if err := os.Chmod(command, 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := externalcommand.Lookup(root, "indexer", "bin", ""); err == nil || !strings.Contains(err.Error(), "executable") {
		t.Fatalf("non-executable prerequisite error = %v", err)
	}

	if _, err := externalcommand.Lookup(root, filepath.Join(root, "missing"), "bin", ""); err == nil || !strings.Contains(err.Error(), "inspect executable") {
		t.Fatalf("missing absolute prerequisite error = %v", err)
	}
}

func TestExplicitRelativePathsIgnorePath(t *testing.T) {
	root := t.TempDir()

	if err := os.MkdirAll(filepath.Join(root, "tools"), 0700); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(root, "tools", "runner")
	if err := os.WriteFile(target, []byte("not executed"), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink("runner", filepath.Join(root, "tools", "link")); err != nil {
		t.Fatal(err)
	}

	for _, command := range []string{"./tools/runner", "tools/runner", "tools/../tools/runner", "tools/link"} {
		want := filepath.Join(root, command)
		got, err := externalcommand.Lookup(root, command, "", "")
		if err != nil || got != want {
			t.Fatalf("Lookup(%q) = %q, %v; want %q", command, got, err, want)
		}
	}

	// Even a PATH candidate with the requested relative suffix is unrelated.
	if err := os.MkdirAll(filepath.Join(root, "fallback", "missing"), 0700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "fallback", "missing", "runner"), []byte("not executed"), 0700); err != nil {
		t.Fatal(err)
	}

	if _, err := externalcommand.Lookup(root, "missing/runner", filepath.Join(root, "fallback"), ""); err == nil || !strings.Contains(err.Error(), "inspect executable") {
		t.Fatalf("missing explicit path used PATH: %v", err)
	}
}

func TestExecutePermissions(t *testing.T) {
	command := filepath.Join(t.TempDir(), "runner")
	if err := os.WriteFile(command, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0100, 0010, 0001, 0600} {
		if err := os.Chmod(command, mode); err != nil {
			t.Fatal(err)
		}
		err := externalcommand.Validate(command)
		if (err == nil) != (mode != 0600) {
			t.Fatalf("mode %o: %v", mode, err)
		}
	}
	if err := externalcommand.Validate(t.TempDir()); err == nil {
		t.Fatal("accepted directory")
	}
}
