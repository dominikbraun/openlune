// Package artifact describes desired native configuration without applying it.
package artifact

import "github.com/dominikbraun/openlune/internal/spec"

// File describes the full contents to render at a path. It does not grant
// ownership or permission to write. Do not use it for JSON files that also hold
// user settings: use JSONEntry for those documents.
type File struct {
	Resource spec.Resource
	// Path uses slashes and is relative to the target repository. This struct
	// does not validate it. Before writing, application must check again that
	// the path and any symlinks stay within the repository.
	Path    string
	Content []byte
	// Executable requests the owner's execute bit for a skill file. Nil keeps
	// the existing permission policy for other files. The writer does not yet
	// support this requirement; skill publication must fail until it does.
	Executable *bool
}

// JSONEntry describes one member of a named top-level JSON object. Ownership
// covers that entry alone. Siblings and unrelated top-level settings are retained.
// Content must encode an object. Planning validates it before publication.
type JSONEntry struct {
	Resource spec.Resource
	Path     string
	Object   string
	Key      string
	Content  []byte
}
