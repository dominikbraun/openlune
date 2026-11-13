package planning

import (
	"errors"
	"fmt"
	"os"
)

// instructionOverlapDisclosures inspects other clients' discovery paths without
// reading their contents or granting permission to write them. Final symlinks
// count as present, including dangling links. os.Root contains parent traversal;
// paths that cannot be inspected produce a disclosure rather than a plan error.
func instructionOverlapDisclosures(repositoryRoot string, names []string) ([]string, error) {
	root, err := os.OpenRoot(repositoryRoot)
	if err != nil {
		return nil, fmt.Errorf("open repository for instruction discovery: %w", err)
	}
	defer root.Close()

	var disclosures []string

	for _, name := range names {
		_, err := root.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			disclosures = append(disclosures, fmt.Sprintf("Instructions at %s could not be inspected: %v; discovery can overlap and client isolation is not guaranteed.", name, err))
			continue
		}

		disclosures = append(disclosures, fmt.Sprintf("Instructions at %s are retained for another client; discovery can overlap and client isolation is not guaranteed.", name))
	}

	return disclosures, nil
}
