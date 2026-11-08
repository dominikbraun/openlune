// Package claudecode reserves the Claude Code integration boundary.
// No native formats or capability mappings are qualified yet.
package claudecode

import (
	"errors"
	"fmt"

	"github.com/dominikbraun/openlune/internal/adapter"
	"github.com/dominikbraun/openlune/internal/client"
	"github.com/dominikbraun/openlune/internal/spec"
)

type Adapter struct{}

var _ adapter.Adapter = Adapter{}

func (Adapter) Definition() adapter.Definition {
	return adapter.Definition{
		Identity: adapter.Identity{
			Client:         client.ClaudeCode,
			AdapterVersion: "development",
		},
	}
}

func (Adapter) Compile(spec.Setup) (adapter.Compilation, error) {
	return adapter.Compilation{}, fmt.Errorf("claude-code compilation is not implemented: %w", errors.ErrUnsupported)
}
