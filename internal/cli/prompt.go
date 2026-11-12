package cli

import (
	"bufio"
	"context"
	"io"
	"strings"

	"github.com/muesli/cancelreader"
)

// promptReader keeps buffered answers across prompts and owns only its reader's
// cancellation resources. It never closes the caller's input. A non-file reader
// may keep a pending Read until its owner unblocks it after cancellation.
type promptReader struct {
	input    io.Reader
	reader   cancelreader.CancelReader
	buffered *bufio.Reader
}

func (p *promptReader) readLine(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	if p.reader == nil {
		input := p.input
		if input == nil {
			input = strings.NewReader("")
		}

		reader, err := cancelreader.NewReader(input)
		if err != nil {
			return "", err
		}

		p.reader = reader
		p.buffered = bufio.NewReader(reader)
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
		if p.reader.Cancel() {
			<-completed
		}

		return "", ctx.Err()
	}
}

func (p *promptReader) close() {
	if p.reader != nil {
		p.reader.Close()
	}
}
