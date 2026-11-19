package planning

import (
	"errors"
	"fmt"
	"os"
)

// instructionOverlapNotices inspects other clients' discovery paths without
// reading their contents or granting permission to write them. Final symlinks
// count as present, including dangling links. os.Root contains parent traversal;
// paths that cannot be inspected produce a notice rather than a plan error.
func instructionOverlapNotices(repositoryRoot string, names []string) ([]string, error) {
	root, err := os.OpenRoot(repositoryRoot)
	if err != nil {
		return nil, fmt.Errorf("open repository for instruction discovery: %w", err)
	}
	defer root.Close()

	var notices []string

	for _, name := range names {
		_, err := root.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			notices = append(notices, fmt.Sprintf("Instructions at %s could not be inspected: %v; the client may also load them.", name, err))
			continue
		}

		notices = append(notices, fmt.Sprintf("Instructions at %s belong to another client; this client may also load them.", name))
	}

	return notices, nil
}
