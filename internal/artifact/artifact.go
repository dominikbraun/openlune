// Package artifact describes desired native configuration without applying it.
package artifact

import "github.com/dominikbraun/openlune/internal/spec"

// File is a desired whole-file artifact, not an authorized write or ownership
// claim. Providers must not use it to replace a shared JSON document; structured
// entry updates need a separate representation before they are supported.
type File struct {
	Resource spec.Resource
	// Path is slash-separated and relative to the target repository. The
	// application boundary must check containment, including symlinks, again
	// at execution time. This struct performs no path validation.
	Path    string
	Content []byte
}
