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

// initializerOutput retains a bounded tail in ordinary output and streams in
// detailed output. The mutex serializes the child's stdout and stderr writers.
type initializerOutput struct {
	mu      sync.Mutex
	pending []byte
	view    *presenter
	details bool
	dropped bool
	// leadIn, when set, runs before the first printed line.
	leadIn func()
}

const initializerTailBytes = 64 * 1024

func (output *initializerOutput) Write(content []byte) (int, error) {
	output.mu.Lock()
	defer output.mu.Unlock()

	count := len(content)
	output.pending = append(output.pending, content...)
	if !output.details {
		if len(output.pending) > initializerTailBytes {
			output.pending = output.pending[len(output.pending)-initializerTailBytes:]
			output.dropped = true
		}

		return count, nil
	}

	output.lines(false)

	return count, nil
}

func (output *initializerOutput) lines(final bool) {
	for {
		line, rest, found := bytes.Cut(output.pending, []byte{'\n'})
		if !found {
			break
		}

		output.print(string(line))
		output.pending = rest
	}

	if final && len(output.pending) != 0 {
		output.print(string(output.pending))
		output.pending = nil
	}
}

func (output *initializerOutput) print(line string) {
	if output.leadIn != nil {
		output.leadIn()
	}

	output.view.line(margin+output.view.styled(output.view.muted, "│ "), terminalText(line))
}

func (output *initializerOutput) flush(failed bool) {
	output.mu.Lock()
	defer output.mu.Unlock()

	if output.details || failed {
		if output.dropped {
			output.view.hint("Earlier output omitted; showing up to the last 64 KiB.")
			_, output.pending, _ = bytes.Cut(output.pending, []byte{'\n'})
		}
		output.lines(true)
	}
	output.pending = nil
	output.dropped = false
}
