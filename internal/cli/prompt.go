package cli

import (
	"bufio"
	"context"
	"io"
	"strings"
)

// promptReader keeps buffered answers across prompts and never closes the
// caller's input. A canceled prompt may leave a Read pending; nothing reads
// the input afterwards.
type promptReader struct {
	input    io.Reader
	buffered *bufio.Reader
}

func (p *promptReader) readLine(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	if p.buffered == nil {
		input := p.input
		if input == nil {
			input = strings.NewReader("")
		}

		p.buffered = bufio.NewReader(input)
	}

	type answer struct {
		line string
		err  error
	}

	completed := make(chan answer, 1)
	go func() {
		line, err := p.buffered.ReadString('\n')
		completed <- answer{
			line: line,
			err:  err,
		}
	}()

	select {
	case result := <-completed:
		if err := ctx.Err(); err != nil {
			return "", err
		}

		return result.line, result.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
