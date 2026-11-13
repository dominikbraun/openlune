package cli_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dominikbraun/openlune/internal/cli"
)

type waitingPromptInput struct {
	reader  io.Reader
	started chan struct{}
}

func (r waitingPromptInput) Read(content []byte) (int, error) {
	close(r.started)

	return r.reader.Read(content)
}

func TestPromptCancellationStopsConfigurationWorkflow(t *testing.T) {
	for _, stage := range []string{"selection", "confirmation"} {
		t.Run(stage, func(t *testing.T) {
			root, app := workflow(t)
			input, writer := io.Pipe()
			defer input.Close()
			defer writer.Close()

			started := make(chan struct{})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			args := []string{"apply"}
			if stage == "confirmation" {
				args = append(args, "--client", "claude-code")
			}

			var stdout, stderr bytes.Buffer
			completed := make(chan int, 1)
			go func() {
				completed <- cli.Run(ctx, args, root, app, cli.Options{
					Input: waitingPromptInput{
						reader:  input,
						started: started,
					},
					Output:      &stdout,
					ErrorOutput: &stderr,
					Interactive: true,
				})
			}()

			select {
			case <-started:
			case <-time.After(3 * time.Second):
				t.Fatal("workflow did not reach prompt")
			}

			cancel()

			select {
			case status := <-completed:
				if status != 1 || !strings.Contains(stderr.String(), "context canceled") {
					t.Fatalf("cancelled prompt: status=%d, stderr=%s", status, &stderr)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("workflow stayed blocked after cancellation")
			}

			for _, name := range []string{"CLAUDE.md", ".openlune/ownership.json"} {
				if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
					t.Fatalf("cancelled prompt published %s: %v", name, err)
				}
			}
		})
	}
}
