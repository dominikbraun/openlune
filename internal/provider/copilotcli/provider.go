// Package copilotcli reserves the Copilot CLI integration boundary.
// No native formats or capability mappings are qualified yet.
package copilotcli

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
			Provider:       provider.CopilotCLI,
			AdapterVersion: "development",
		},
	}
}

func (Provider) Compile(spec.Setup) (provider.Compilation, error) {
	return provider.Compilation{}, fmt.Errorf("copilot-cli compilation is not implemented: %w", errors.ErrUnsupported)
}
