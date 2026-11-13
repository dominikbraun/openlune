package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestInitializerOutputEscapesControlsAndKeepsPartialUTF8(t *testing.T) {
	var buffer bytes.Buffer
	output := initializerOutput{view: newPresenter(&buffer, Terminal{Width: 200}, "never", true)}
	for _, content := range [][]byte{[]byte("caf\xc3"), []byte("\xa9\x1b[2J\n"), []byte("unfinished")} {
		if _, err := output.Write(content); err != nil {
			t.Fatal(err)
		}
	}

	output.flush()
	if strings.Contains(buffer.String(), "\x1b") || !strings.Contains(buffer.String(), `café\x1b[2J`) || !strings.Contains(buffer.String(), "unfinished") {
		t.Fatalf("initializer output changed UTF-8 or emitted terminal controls: %q", buffer.String())
	}
}
