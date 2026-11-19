// Package processcommand constructs direct child processes. Callers retain Go's
// exec.Cmd lifecycle, streams and environment.
package processcommand

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"slices"
)

// CommandContext prepares a command in directory without starting it. Windows batch wrappers
// use cmd.exe with encoding for wrappers forwarding to modern CRT consumers
// (including Node). A wrapper owns subsequent parameter expansion and parsing;
// Go programs retain different legacy doubled-quote parsing. Other commands use
// Go's encoding directly. Context cancellation kills the started process.
func CommandContext(ctx context.Context, directory, executable string, args ...string) (*exec.Cmd, error) {
	return commandContext(ctx, directory, executable, args)
}

// Command prepares a command like CommandContext without killing it on
// cancellation. Use it with RunForwardingSignals.
func Command(directory, executable string, args ...string) (*exec.Cmd, error) {
	return commandContext(context.Background(), directory, executable, args)
}

// RunForwardingSignals starts command unless ctx is already done, forwards the
// signals this process receives to it and waits for it to exit, however long
// that takes. Forwarding is registered before the final context check, so a
// signal arriving after that check reaches the started process. A signal
// ignored on entry stays ignored, by this process and the started one.
func RunForwardingSignals(ctx context.Context, command *exec.Cmd) error {
	// Notify would stop ignoring an inherited ignored signal, such as SIGHUP
	// under nohup, and the started process would no longer inherit that.
	forwarded := slices.DeleteFunc(slices.Clone(forwardedSignals), signal.Ignored)

	signals := make(chan os.Signal, len(forwarded))
	if len(forwarded) > 0 {
		signal.Notify(signals, forwarded...)
		defer signal.Stop(signals)
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if err := command.Start(); err != nil {
		return err
	}

	exited := make(chan error, 1)
	go func() {
		exited <- command.Wait()
	}()

	for {
		select {
		case received := <-signals:
			// Signaling fails only once the process has exited, which Wait reports.
			_ = command.Process.Signal(received)
		case err := <-exited:
			return err
		}
	}
}
