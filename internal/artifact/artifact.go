// Package artifact describes desired native configuration without applying it.
package artifact

import "github.com/dominikbraun/openlune/internal/spec"

// File describes the full contents to render at a path. It does not grant
// ownership or permission to write. Do not use it for JSON files that also hold
// user settings: replacing the file could erase them. Editing individual entries
// needs a separate artifact type, which is not implemented yet.
type File struct {
	Resource spec.Resource
	// Path uses slashes and is relative to the target repository. This struct
	// does not validate it. Before writing, application must check again that
	// the path and any symlinks stay within the repository.
	Path    string
	Content []byte
}
