// Package artifact describes desired native configuration without applying it.
package artifact

import "github.com/dominikbraun/openlune/internal/spec"

// File is a desired whole-file artifact, not an authorized write or ownership
// claim. It describes the entire file's contents. Do not use it for JSON files
// that also contain user-managed settings: replacing the file could erase them.
// Updating individual entries while preserving other settings requires a
// separate artifact type, which is not implemented yet.
type File struct {
	Resource spec.Resource
	// Path is slash-separated and relative to the target repository. The
	// application boundary must check containment, including symlinks, again
	// at execution time. This struct performs no path validation.
	Path    string
	Content []byte
}
