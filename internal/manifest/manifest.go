// Package manifest owns manifest discovery, strict decoding, source loading,
// containment checks, and validation before constructing a resolved spec.
// Parsing and the first-slice schema are not implemented yet.
package manifest

import (
	"context"

	"github.com/dominikbraun/openlune/internal/spec"
)

const DefaultPath = "openlune/manifest.yaml"

type Request struct {
	RepositoryRoot string
	// An empty Path requests DefaultPath. Source paths resolve relative to
	// the selected manifest, not the process's working directory.
	Path string
}

// Document preserves source inputs for later stale-input checks. Setup must
// not silently omit declarations that the loader cannot support.
type Document struct {
	Path    string
	Content []byte
	Setup   spec.Setup
}

type Loader interface {
	Load(context.Context, Request) (Document, error)
}
