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
	// SharingLimit is set when another client renders the same declaration
	// differently. It is not part of the entry.
	SharingLimit *SharingLimit
}

// SharingLimit explains one conflict between clients sharing an entry.
type SharingLimit struct {
	// Content is the entry the other client renders, in the form of Entry.Content.
	Content []byte
	// Reason says why the two differ and what resolves it. It is reported only
	// when the other client's entry is Content, so it never explains a
	// difference with another cause.
	Reason string
}
