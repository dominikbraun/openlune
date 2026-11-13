package cli

import (
	"bytes"
	"fmt"
	"sync"

	"github.com/dominikbraun/openlune/internal/initialization"
)

type initializationOptions struct {
	decisions map[string]initialization.Decision
}

func (options *initializationOptions) add(id string, decision initialization.Decision) error {
	if _, err := initialization.AttemptPath(id); err != nil {
		return err
	}

	if options.decisions == nil {
		options.decisions = make(map[string]initialization.Decision)
	}

	if _, duplicate := options.decisions[id]; duplicate {
		return fmt.Errorf("initialization decision for %s was already supplied; use exactly one retry or rerun option per server", id)
	}

	options.decisions[id] = decision

	return nil
}

// initializerOutput renders complete lines from both child streams. Keeping
// partial lines avoids splitting UTF-8 and escaping terminal controls in chunks.
type initializerOutput struct {
	mu      sync.Mutex
	pending []byte
	view    *presenter
}

func (output *initializerOutput) Write(content []byte) (int, error) {
	output.mu.Lock()
	defer output.mu.Unlock()

	output.pending = append(output.pending, content...)

	for {
		line, rest, found := bytes.Cut(output.pending, []byte{'\n'})
		if !found {
			break
		}

		output.view.field("Initializer", string(line))
		output.pending = rest
	}

	return len(content), nil
}

func (output *initializerOutput) flush() {
	output.mu.Lock()
	defer output.mu.Unlock()

	if len(output.pending) != 0 {
		output.view.field("Initializer", string(output.pending))
		output.pending = nil
	}
}
