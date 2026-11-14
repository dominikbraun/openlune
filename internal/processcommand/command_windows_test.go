package processcommand

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestWindowsNodeWrapperLiteralArguments(t *testing.T) {
	node, err := exec.LookPath("node.exe")
	if err != nil {
		t.Skip("native Node executable unavailable")
	}

	root := t.TempDir()
	output := filepath.Join(root, "arguments.json")
	marker := filepath.Join(root, "must-not-exist")
	script := filepath.Join(root, "arguments.js")
	if err := os.WriteFile(script, []byte(`require('fs').writeFileSync(process.env.OPENLUNE_BATCH_OUTPUT, JSON.stringify(process.argv.slice(2)))`), 0600); err != nil {
		t.Fatal(err)
	}

	args := []string{"", "space value", "日本語", `%PATH%`, `!PATH!`, `quote" value`, `end\`, `a&b|c<d>e(f)^g`, `" & echo injected > "` + marker}
	for _, extension := range []string{".cmd", ".BaT"} {
		wrapper := filepath.Join(root, "node wrapper & spaces"+extension)
		body := "@echo off\r\n@\"" + node + "\" \"" + script + "\" %*\r\n"
		if err := os.WriteFile(wrapper, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}

		directory := root
		executable := wrapper
		if extension == ".BaT" {
			directory = `\\?\` + root
			executable = `\\?\` + wrapper
		}

		command, err := CommandContext(context.Background(), directory, executable, args...)
		if err != nil {
			t.Fatal(err)
		}

		command.Env = append(os.Environ(), "OPENLUNE_BATCH_OUTPUT="+output)
		if data, err := command.CombinedOutput(); err != nil {
			t.Fatalf("execute Node wrapper: %v: %s", err, data)
		}

		data, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}

		var actual []string
		if err := json.Unmarshal(data, &actual); err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(actual, args) {
			t.Fatalf("Node arguments = %#v; want %#v", actual, args)
		}

		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("shell injection marker: %v", err)
		}
	}
}

func TestWindowsBatchPathBoundaries(t *testing.T) {
	root := t.TempDir()
	ordinary := filepath.Join(root, "wrapper.cmd")
	extended := `\\?\` + ordinary

	command, err := CommandContext(context.Background(), `\\?\`+root, extended, "literal")
	if err != nil {
		t.Fatal(err)
	}

	if command.Dir != root || !strings.Contains(command.SysProcAttr.CmdLine, `"`+ordinary+`"`) || strings.Contains(command.SysProcAttr.CmdLine, `\\?\`) {
		t.Fatalf("extended DOS paths not normalized: directory=%q, line=%q", command.Dir, command.SysProcAttr.CmdLine)
	}

	for _, directory := range []string{`\\server\share\repository`, `\\?\UNC\server\share\repository`} {
		if _, err := CommandContext(context.Background(), directory, ordinary); err == nil {
			t.Fatalf("accepted batch UNC working directory %q", directory)
		}

		command, err := CommandContext(context.Background(), directory, filepath.Join(root, "direct.exe"))
		if err != nil || command.Dir != directory {
			t.Fatalf("direct executable UNC working directory = %v, %v", command, err)
		}
	}

	for _, executable := range []string{`\\?\UNC\server\share\wrapper.cmd`, `\\?\C:\tools\..\wrapper.cmd`} {
		if _, err := CommandContext(context.Background(), root, executable); err == nil {
			t.Fatalf("accepted unsupported extended batch path %q", executable)
		}
	}
}
