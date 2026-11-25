// Package artifact describes desired native configuration without applying it.
package artifact

import "github.com/dominikbraun/openlune/internal/spec"

// File describes the full contents to render at a path. It does not grant
// ownership or permission to write. Do not use it for JSON files that also hold
// user settings: use Entry for those documents.
type File struct {
	Resource spec.Resource
	// Path uses slashes and is relative to the target repository. This struct
	// does not validate it. Before writing, application must check again that
	// the path and any symlinks stay within the repository.
	Path    string
	Content []byte
	// Executable requests the owner's execute bit for a skill file. Nil keeps
	// the existing permission policy for other files. Updates change only this
	// bit and preserve unrelated current permissions.
	Executable *bool
}

// Entry describes one member of a named top-level object. Ownership
// covers that entry alone. Siblings and unrelated top-level settings are retained.
// Content uses JSON to describe the entry value independently of its document
// format. Planning validates it before publication.
type Entry struct {
	Resource spec.Resource
	Path     string
	// Format is empty for JSON, or "toml" for a TOML document.
	Format  string
	Object  string
	Key     string
	Content []byte
	// SharingLimit says why another client using this entry may need different
	// content for the same declaration, and what resolves it. It is reported
	// when such a client conflicts; it is not part of the entry.
	SharingLimit string
}
