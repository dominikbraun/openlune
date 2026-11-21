package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestPromptReaderKeepsBufferedAnswers(t *testing.T) {
	reader := promptReader{input: strings.NewReader("claude-code\nyes\n")}
	defer reader.close()

	for _, want := range []string{"claude-code\n", "yes\n"} {
		line, err := reader.readLine(context.Background())
		if err != nil || line != want {
			t.Fatalf("answer = %q, %v; want %q", line, err, want)
		}
	}

	if _, err := reader.readLine(context.Background()); !errors.Is(err, io.EOF) {
		t.Fatalf("exhausted input: %v", err)
	}
}

func TestPromptReaderCancelsFileInputWithoutClosingIt(t *testing.T) {
	input, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	defer writer.Close()

	reader := promptReader{input: input}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	completed := make(chan error, 1)
	go func() {
		_, err := reader.readLine(ctx)
		reader.close()
		completed <- err
	}()

	// Leave the pipe open without sending an answer, just as an idle terminal.
	select {
	case err := <-completed:
		t.Fatalf("prompt returned before cancellation: %v", err)
	case <-time.After(20 * time.Millisecond):
	}

	cancel()

	select {
	case err := <-completed:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("file prompt stayed blocked after cancellation")
	}

	if _, err := input.Stat(); err != nil {
		t.Fatalf("prompt closed caller input: %v", err)
	}

	// Windows can cancel console reads only. A canceled pipe read stays pending
	// until the writer closes, and pipes have no read deadline to bound the check.
	if runtime.GOOS == "windows" {
		return
	}

	// No canceled read may remain behind to consume the next caller's input.
	if err := input.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}

	if _, err := writer.Write([]byte("next\n")); err != nil {
		t.Fatal(err)
	}

	content := make([]byte, len("next\n"))
	if _, err := io.ReadFull(input, content); err != nil || string(content) != "next\n" {
		t.Fatalf("input cannot be reused: %q, %v", content, err)
	}
}
