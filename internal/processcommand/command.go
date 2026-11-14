// Package processcommand constructs direct child processes. Callers retain Go's
// exec.Cmd lifecycle, streams, environment and context cancellation contract.
package processcommand

import (
	"context"
	"os/exec"
)

// CommandContext prepares a command in directory without starting it. Windows batch wrappers
// use cmd.exe with encoding for wrappers forwarding to modern CRT consumers
// (including Node). A wrapper owns subsequent parameter expansion and parsing;
// Go programs retain different legacy doubled-quote parsing. Other commands use
// Go's encoding directly.
func CommandContext(ctx context.Context, directory, executable string, args ...string) (*exec.Cmd, error) {
	return commandContext(ctx, directory, executable, args)
}
