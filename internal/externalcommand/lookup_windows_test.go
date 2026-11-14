package externalcommand_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/dominikbraun/openlune/internal/externalcommand"
)

func TestWindowsLookup(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"runner.CmD", "runner.EXE", "link-target.exe"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("not executed"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	for _, test := range []struct {
		command string
		pathExt string
		want    string
	}{
		{
			command: "runner",
			pathExt: ".CMD;.EXE",
			want:    "runner.CmD",
		},
		{
			command: "runner",
			pathExt: ".EXE;.CMD",
			want:    "runner.EXE",
		},
		{
			command: `bin/runner`,
			pathExt: ".CMD",
			want:    "runner.CmD",
		},
		{
			command: `bin\runner.EXE`,
			pathExt: ".CMD",
			want:    "runner.EXE",
		},
	} {
		found, err := externalcommand.LookupWithPathExt(root, test.command, "bin", test.pathExt)
		if err != nil || !strings.EqualFold(found, filepath.Join(bin, test.want)) {
			t.Fatalf("lookup %#v = %q, %v", test, found, err)
		}
	}

	if _, err := externalcommand.LookupWithPathExt(root, `missing\runner`, bin, ".CMD"); err == nil {
		t.Fatal("explicit path fell back to PATH")
	}

	if _, err := externalcommand.LookupWithPathExt(root, "runner", "", ".CMD"); err == nil {
		t.Fatal("empty PATH searched current directory")
	}

	if err := externalcommand.Validate(bin); err == nil {
		t.Fatal("accepted directory")
	}

	t.Run("symlink", func(t *testing.T) {
		link := filepath.Join(bin, "link.exe")
		if err := os.Symlink("link-target.exe", link); err != nil {
			if errors.Is(err, syscall.Errno(1314)) {
				t.Skip("symlink creation requires Windows Developer Mode or privilege")
			}

			t.Fatal(err)
		}

		if err := externalcommand.Validate(link); err != nil {
			t.Fatalf("executable symlink: %v", err)
		}
	})
}

func TestWindowsSameDriveRelativeUsesRepository(t *testing.T) {
	root := t.TempDir()
	executable := filepath.Join(root, "runner.exe")
	if err := os.WriteFile(executable, []byte("not executed"), 0600); err != nil {
		t.Fatal(err)
	}

	driveRelative := filepath.VolumeName(root) + "runner.exe"
	found, err := externalcommand.LookupWithPathExt(root, driveRelative, "", ".EXE")
	if err != nil || !strings.EqualFold(found, executable) {
		t.Fatalf("same-drive path selected %q, %v; want %q", found, err, executable)
	}

	found, err = externalcommand.LookupWithPathExt(root, "runner.exe", filepath.VolumeName(root)+".", ".EXE")
	if err != nil || !strings.EqualFold(found, executable) {
		t.Fatalf("same-drive PATH selected %q, %v; want %q", found, err, executable)
	}
}

func TestWindowsOtherDriveRelativeUsesNativeDirectory(t *testing.T) {
	workingDirectory := t.TempDir()
	t.Chdir(workingDirectory)

	executable := filepath.Join(workingDirectory, "runner.exe")
	if err := os.WriteFile(executable, []byte("not executed"), 0600); err != nil {
		t.Fatal(err)
	}

	// A UNC repository has a different volume from the local working drive.
	// Lookup need not access the repository to select an explicit other-drive path.
	command := filepath.VolumeName(workingDirectory) + "runner.exe"
	found, err := externalcommand.LookupWithPathExt(`\\server\share\repository`, command, "", ".EXE")
	if err != nil || !strings.EqualFold(found, executable) {
		t.Fatalf("other-drive path selected %q, %v; want native directory %q", found, err, executable)
	}
}
