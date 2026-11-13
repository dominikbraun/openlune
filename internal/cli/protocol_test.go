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
	code := cli.Run(context.Background(), []string{"mcp", "run", "--root", root, "--server", "echo"}, root, nil, cli.Options{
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
