//go:build !windows

package processcommand

import (
	"context"
	"os/exec"
)

func commandContext(ctx context.Context, directory, executable string, args []string) (*exec.Cmd, error) {
	command := exec.CommandContext(ctx, executable, args...)
	command.Dir = directory

	return command, nil
}
