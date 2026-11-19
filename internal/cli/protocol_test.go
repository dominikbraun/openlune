package cli_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/charmbracelet/colorprofile"

	"github.com/dominikbraun/openlune/internal/cli"
)

func TestMCPProtocolBypassesPresentation(t *testing.T) {
	requirePOSIXFixture(t, "fixture uses /bin/cat")

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(root, ".openlune"), 0700); err != nil {
		t.Fatal(err)
	}

	content := fmt.Sprintf(`{"version":1,"repositoryRoot":%q,"servers":{"echo":{"external":{"command":"/bin/cat"}}}}`, root)
	if err := os.WriteFile(filepath.Join(root, ".openlune/mcp.json"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	protocol := "{\"jsonrpc\":\"2.0\"}\n\x1b[31m\r\t日本語"
	var output, errorOutput bytes.Buffer
	terminal := cli.Terminal{
		IsTerminal: true,
		Width:      80,
		Profile:    colorprofile.TrueColor,
	}
	for _, arguments := range [][]string{
		{"--root", root},
		{"--directory", root},
		{"-C", filepath.Base(root)},
		{},
	} {
		output.Reset()
		errorOutput.Reset()
		invocationDirectory := filepath.Dir(root)
		if len(arguments) == 0 {
			invocationDirectory = root
		}

		args := append([]string{"mcp", "run"}, arguments...)
		args = append(args, "--server", "echo")
		code := cli.Run(context.Background(), args, invocationDirectory, nil, cli.Options{
			Input:          strings.NewReader(protocol),
			Output:         &output,
			ErrorOutput:    &errorOutput,
			Interactive:    true,
			OutputTerminal: terminal,
			ErrorTerminal:  terminal,
		})

		if code != 0 || output.String() != protocol || errorOutput.Len() != 0 {
			t.Fatalf("presentation changed MCP bytes: code=%d stdout=%q stderr=%q", code, &output, &errorOutput)
		}
	}
}

func TestMCPDirectoryErrors(t *testing.T) {
	root := t.TempDir()
	for _, test := range []struct {
		args []string
		want string
	}{
		{
			args: []string{"--directory", root},
			want: "requires --server",
		},
		{
			args: []string{"--root", root, "-C", root, "--server", "echo"},
			want: "use either --root",
		},
		{
			args: []string{"--directory", "missing", "--server", "echo"},
			want: "open project directory",
		},
	} {
		var output, errorOutput bytes.Buffer
		code := cli.Run(context.Background(), append([]string{"mcp", "run"}, test.args...), root, nil, cli.Options{
			Output:      &output,
			ErrorOutput: &errorOutput,
		})
		if code == 0 || output.Len() != 0 || !strings.Contains(errorOutput.String(), test.want) {
			t.Fatalf("args=%v code=%d stdout=%q stderr=%q", test.args, code, &output, &errorOutput)
		}
	}
}

func TestMCPServerSignalsAndExitStatus(t *testing.T) {
	requirePOSIXFixture(t, "fixture uses /bin/sh and POSIX signals")

	for _, test := range []struct {
		name    string
		script  string
		signal  syscall.Signal
		ignored bool
		code    int
		output  string
	}{
		{
			name:   "graceful shutdown",
			script: `trap 'echo stopped; exit 0' HUP; echo ready; i=0; while [ "$i" -lt 200 ]; do sleep 0.05; i=$((i+1)); done; exit 1`,
			signal: syscall.SIGHUP,
			code:   0,
			output: "stopped\n",
		},
		{
			name:   "server exit status",
			script: `echo ready; exit 3`,
			code:   3,
		},
		{
			name:   "ended by signal",
			script: `echo ready; exec sleep 60`,
			signal: syscall.SIGTERM,
			code:   128 + int(syscall.SIGTERM),
		},
		{
			// The pause gives a wrongly forwarded signal time to end the server.
			name:    "ignored on entry",
			script:  `echo ready; sleep 0.3; echo survived`,
			signal:  syscall.SIGHUP,
			ignored: true,
			code:    0,
			output:  "survived\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.ignored {
				signal.Ignore(test.signal)

				// Reset leaves an ignored signal ignored; a registration ends it.
				defer func() {
					restored := make(chan os.Signal, 1)
					signal.Notify(restored, test.signal)
					signal.Stop(restored)
				}()
			}

			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}

			if err := os.Mkdir(filepath.Join(root, ".openlune"), 0700); err != nil {
				t.Fatal(err)
			}

			script, err := json.Marshal(test.script)
			if err != nil {
				t.Fatal(err)
			}

			content := fmt.Sprintf(`{"version":1,"repositoryRoot":%q,"servers":{"server":{"external":{"command":"/bin/sh","args":["-c",%s]}}}}`, root, script)
			if err := os.WriteFile(filepath.Join(root, ".openlune/mcp.json"), []byte(content), 0600); err != nil {
				t.Fatal(err)
			}

			reader, writer := io.Pipe()
			var errorOutput bytes.Buffer
			codes := make(chan int, 1)
			go func() {
				code := cli.Run(context.Background(), []string{"mcp", "run", "--root", root, "--server", "server"}, root, nil, cli.Options{
					Output:      writer,
					ErrorOutput: &errorOutput,
				})
				writer.Close()
				codes <- code
			}()

			lines := bufio.NewReader(reader)
			if ready, err := lines.ReadString('\n'); ready != "ready\n" {
				t.Fatalf("server did not report readiness: %q, %v", ready, err)
			}

			// Signal only after readiness: forwarding is registered before the
			// server starts, so the default action cannot end the test process.
			if test.signal != 0 {
				process, err := os.FindProcess(os.Getpid())
				if err != nil {
					t.Fatal(err)
				}

				if err := process.Signal(test.signal); err != nil {
					t.Fatal(err)
				}
			}

			output, err := io.ReadAll(lines)
			if err != nil {
				t.Fatal(err)
			}

			code := <-codes
			if code != test.code || string(output) != test.output || errorOutput.Len() != 0 {
				t.Fatalf("code=%d stdout=%q stderr=%q; want code=%d stdout=%q", code, output, &errorOutput, test.code, test.output)
			}
		})
	}
}
