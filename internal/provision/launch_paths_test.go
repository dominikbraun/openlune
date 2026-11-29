package provision

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLaunchPathsAcrossInstallations(t *testing.T) {
	requirePOSIXFixture(t, "fixture checks POSIX executable permissions and symlink paths")

	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	first := filepath.Join(directory, "first")
	second := filepath.Join(directory, "second")
	outside := filepath.Join(directory, "outside")
	writeTestFile(t, filepath.Join(first, "bin/server"), "#!/bin/sh\nexit 0\n", 0700)
	writeTestFile(t, filepath.Join(second, "bin/server"), "#!/bin/sh\nexit 0\n", 0700)
	writeTestFile(t, filepath.Join(outside, "bin/server"), "#!/bin/sh\nexit 0\n", 0700)
	roots := []string{first, second}

	for _, test := range []struct {
		name   string
		parent string
		target string
		valid  bool
	}{
		{
			name:   "absolute cross-tool link",
			parent: second,
			target: filepath.Join(first, "bin"),
			valid:  true,
		},
		{
			name:   "relative cross-tool link",
			parent: second,
			target: "../first/bin",
			valid:  true,
		},
		{
			name:   "escaping link",
			parent: second,
			target: filepath.Join(outside, "bin"),
		},
		{
			name:   "external link into installation",
			parent: outside,
			target: filepath.Join(first, "bin"),
			valid:  true,
		},
		{
			name:   "dangling link",
			parent: second,
			target: "../missing/bin",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			link := filepath.Join(test.parent, "linked-bin")
			if err := os.Symlink(test.target, link); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Remove(link); err != nil {
					t.Error(err)
				}
			})

			if err := installedExecutable(roots, filepath.Join(link, "server")); (err == nil) != test.valid {
				t.Fatalf("executable validation: valid=%t, error=%v", test.valid, err)
			}

			if err := validateLaunchPath(link, roots); (err == nil) != test.valid {
				t.Fatalf("PATH validation: valid=%t, error=%v", test.valid, err)
			}
		})
	}
}

func TestLaunchPathsThroughVersionLinks(t *testing.T) {
	requirePOSIXFixture(t, "fixture checks POSIX executable permissions and symlink paths")

	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	installation := filepath.Join(directory, "node", "22.23.5")
	outside := filepath.Join(directory, "outside")
	writeTestFile(t, filepath.Join(installation, "bin/server"), "#!/bin/sh\nexit 0\n", 0700)
	writeTestFile(t, filepath.Join(outside, "bin/server"), "#!/bin/sh\nexit 0\n", 0700)
	roots := []string{installation}

	for _, test := range []struct {
		name   string
		target string
		valid  bool
	}{
		{
			name:   "link to the installation",
			target: "./22.23.5",
			valid:  true,
		},
		{
			name:   "link to another directory",
			target: outside,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			link := filepath.Join(directory, "node", "22")
			if err := os.Symlink(test.target, link); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Remove(link); err != nil {
					t.Error(err)
				}
			})

			if err := installedExecutable(roots, filepath.Join(link, "bin/server")); (err == nil) != test.valid {
				t.Fatalf("executable validation: valid=%t, error=%v", test.valid, err)
			}

			if err := validateLaunchPath(filepath.Join(link, "bin"), roots); (err == nil) != test.valid {
				t.Fatalf("PATH validation: valid=%t, error=%v", test.valid, err)
			}
		})
	}
}
