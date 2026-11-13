package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/charmbracelet/colorprofile"

	"github.com/dominikbraun/openlune/internal/cli"
)

func TestMCPProtocolBypassesPresentation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses /bin/cat")
	}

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
