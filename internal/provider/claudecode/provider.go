// Package claudecode reserves the Claude Code integration boundary.
// No native formats or capability mappings are qualified yet.
package claudecode

import (
	"errors"
	"fmt"

	"github.com/dominikbraun/openlune/internal/provider"
	"github.com/dominikbraun/openlune/internal/spec"
)

type Provider struct{}

var _ provider.Provider = Provider{}

func (Provider) Definition() provider.Definition {
	return provider.Definition{
		Identity: provider.Identity{
			Provider:       provider.ClaudeCode,
			AdapterVersion: "development",
		},
	}
}

func (Provider) Compile(spec.Setup) (provider.Compilation, error) {
	return provider.Compilation{}, fmt.Errorf("claude-code compilation is not implemented: %w", errors.ErrUnsupported)
}
