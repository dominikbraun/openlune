package processcommand

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// Windows cannot deliver signals to another process. Console control events
// reach every process attached to the console, including the child.
var forwardedSignals []os.Signal

func commandContext(ctx context.Context, directory, executable string, args []string) (*exec.Cmd, error) {
	extension := filepath.Ext(executable)
	if !strings.EqualFold(extension, ".cmd") && !strings.EqualFold(extension, ".bat") {
		command := exec.CommandContext(ctx, executable, args...)
		command.Dir = directory

		return command, nil
	}

	var err error
	directory, err = batchPath(directory)
	if err != nil {
		return nil, fmt.Errorf("batch working directory: %w", err)
	}

	if strings.HasPrefix(filepath.VolumeName(directory), `\\`) {
		return nil, fmt.Errorf("batch working directory %q: cmd.exe cannot preserve a UNC current directory; use a mapped drive", directory)
	}

	executable, err = batchPath(executable)
	if err != nil {
		return nil, fmt.Errorf("batch executable: %w", err)
	}

	line, err := batchCommandLine(executable, args)
	if err != nil {
		return nil, err
	}

	systemDirectory, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, fmt.Errorf("locate Windows command interpreter for %s: %w", executable, err)
	}

	command := exec.CommandContext(ctx, filepath.Join(systemDirectory, "cmd.exe"))
	command.Dir = directory
	command.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
	return command, nil
}

// cmd.exe cannot use verbatim paths. Only remove a DOS namespace prefix when
// GetFullPathName confirms that ordinary Windows path parsing keeps it unchanged,
// following Rust std's to_user_path conversion.
func batchPath(path string) (string, error) {
	if !strings.HasPrefix(path, `\\?\`) {
		return path, nil
	}

	ordinary := strings.TrimPrefix(path, `\\?\`)
	if len(ordinary) < 3 || ordinary[1] != ':' || ordinary[2] != '\\' {
		return "", fmt.Errorf("cmd.exe cannot execute with extended path %q; use an ordinary DOS or mapped-drive path", path)
	}

	expanded, err := windows.FullPath(ordinary)
	if err != nil {
		return "", fmt.Errorf("normalize extended path %q for cmd.exe: %w", path, err)
	}

	if expanded != ordinary {
		return "", fmt.Errorf("extended path %q changes meaning under cmd.exe path parsing", path)
	}

	return ordinary, nil
}
