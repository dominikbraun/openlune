// Package gitexclude keeps a checkout's generated files out of Git through
// the repository's info/exclude, which Git neither commits nor shares with
// other clones.
package gitexclude

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const (
	blockStart = "# openlune:begin "
	blockEnd   = "# openlune:end"
)

var patternEscapes = strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`, `[`, `\[`)

// Update makes the block of directory in its repository's exclude file list
// exactly paths, which are slash-separated and relative to directory. Linked
// worktrees share that file and its patterns apply in each of them, so every
// checkout directory has a block of its own; a block whose directory is
// confirmed missing is dropped. All other lines are kept.
//
// It reports whether it changed the file. It changes nothing when the block
// is current, and when directory is not in a Git work tree or Git is not
// installed: Git locates the file, and without it there is nothing to keep
// files out of.
func Update(ctx context.Context, directory string, paths []string) (bool, error) {
	command := exec.CommandContext(ctx, "git", "rev-parse", "--is-inside-work-tree", "--show-prefix", "--show-toplevel", "--path-format=absolute", "--git-path", "info/exclude")
	command.Dir = directory

	output, err := command.Output()
	if ctx.Err() != nil {
		return false, fmt.Errorf("locate the Git exclude file: %w", ctx.Err())
	}
	if err != nil {
		return false, nil
	}

	located := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	if len(located) != 4 || located[0] != "true" {
		return false, nil
	}

	prefix, topLevel, file := located[1], located[2], filepath.FromSlash(located[3])
	var block []string

	for _, name := range paths {
		// A pattern is one line; a path that spans lines cannot be listed.
		if !strings.ContainsAny(name, "\r\n") {
			block = append(block, pattern(prefix+name))
		}
	}

	slices.Sort(block)
	block = slices.Compact(block)

	// Git reports both parts canonically, so one checkout has one block
	// however its directory was named on the command line.
	checkout := strings.TrimSuffix(topLevel+"/"+prefix, "/")

	if len(block) != 0 {
		block = append(append([]string{blockStart + checkout}, block...), blockEnd)
	}

	previous, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("read %s: %w", file, err)
	}

	next, err := rewrite(string(previous), checkout, block)
	if err != nil {
		return false, fmt.Errorf("update %s: %w", file, err)
	}

	if next == string(previous) {
		return false, nil
	}

	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		return false, fmt.Errorf("create directory of %s: %w", file, err)
	}

	if err := os.WriteFile(file, []byte(next), 0644); err != nil {
		return false, fmt.Errorf("write %s: %w", file, err)
	}

	return true, nil
}

// pattern matches exactly one path below the top level of the work tree.
func pattern(name string) string {
	escaped := patternEscapes.Replace(name)
	trimmed := strings.TrimRight(escaped, " ")

	// Git drops trailing spaces unless they are escaped.
	return "/" + trimmed + strings.Repeat(`\ `, len(escaped)-len(trimmed))
}

// rewrite replaces the block of checkout in place, so that checkouts taking
// turns leave the file as it is, and appends a block it does not have yet.
func rewrite(content, checkout string, block []string) (string, error) {
	lines := strings.Split(content, "\n")
	var kept []string
	written := false

	for index := 0; index < len(lines); index++ {
		owner, found := strings.CutPrefix(strings.TrimSuffix(lines[index], "\r"), blockStart)
		if !found {
			kept = append(kept, lines[index])

			continue
		}

		length := slices.IndexFunc(lines[index+1:], func(line string) bool { return strings.TrimSuffix(line, "\r") == blockEnd })
		if length < 0 {
			return "", fmt.Errorf("the OpenLune block of %s has no %q line; remove the block, then run the command again", owner, blockEnd)
		}

		end := index + 1 + length

		if owner == checkout {
			if !written {
				kept = append(kept, block...)
				written = true
			}
		} else if _, err := os.Stat(owner); !errors.Is(err, fs.ErrNotExist) {
			// Another checkout's block goes only when its directory is
			// confirmed missing; one that cannot be inspected keeps it.
			kept = append(kept, lines[index:end+1]...)
		}

		index = end
	}

	next := strings.Join(kept, "\n")

	if !written && len(block) != 0 {
		if next != "" && !strings.HasSuffix(next, "\n") {
			next += "\n"
		}

		next += strings.Join(block, "\n") + "\n"
	}

	return next, nil
}
