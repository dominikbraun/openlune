//go:build darwin || linux

package manifest_test

import (
	"path/filepath"
	"syscall"
	"testing"
)

func TestSkillTreeRejectsFIFOWithoutOpeningIt(t *testing.T) {
	root := skillRepository(t)

	if err := syscall.Mkfifo(filepath.Join(root, "openlune/skills/review/pipe"), 0600); err != nil {
		t.Fatal(err)
	}

	assertSkillLoadError(t, root, "regular files or directories")
}
