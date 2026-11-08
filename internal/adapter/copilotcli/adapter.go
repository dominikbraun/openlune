// Package copilotcli reserves the Copilot CLI integration boundary.
// No native formats or capability mappings are qualified yet.
package copilotcli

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
			Client:         client.CopilotCLI,
			AdapterVersion: "development",
		},
	}
}

func (Adapter) Compile(spec.Setup) (adapter.Compilation, error) {
	return adapter.Compilation{}, fmt.Errorf("copilot-cli compilation is not implemented: %w", errors.ErrUnsupported)
}
