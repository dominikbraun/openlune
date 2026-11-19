//go:build !windows

package processcommand

import (
	"context"
	"os"
	"os/exec"
	"syscall"
)

var forwardedSignals = []os.Signal{
	syscall.SIGINT,
	syscall.SIGTERM,
	syscall.SIGHUP,
	syscall.SIGQUIT,
}

func commandContext(ctx context.Context, directory, executable string, args []string) (*exec.Cmd, error) {
	command := exec.CommandContext(ctx, executable, args...)
	command.Dir = directory

	return command, nil
}
