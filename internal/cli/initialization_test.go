package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestInitializerOutputEscapesControlsAndKeepsPartialUTF8(t *testing.T) {
	var buffer bytes.Buffer
	output := initializerOutput{
		view:    newPresenter(&buffer, Terminal{Width: 200}, "never", true),
		details: true,
	}
	for _, content := range [][]byte{[]byte("caf\xc3"), []byte("\xa9\x1b[2J\n"), []byte("unfinished")} {
		if _, err := output.Write(content); err != nil {
			t.Fatal(err)
		}
	}

	output.flush(false)
	if strings.Contains(buffer.String(), "\x1b") || !strings.Contains(buffer.String(), `café\x1b[2J`) || !strings.Contains(buffer.String(), "unfinished") {
		t.Fatalf("initializer output changed UTF-8 or emitted terminal controls: %q", buffer.String())
	}
}

func TestInitializerOutputModes(t *testing.T) {
	for _, details := range []bool{false, true} {
		for _, failed := range []bool{false, true} {
			var buffer bytes.Buffer
			output := initializerOutput{
				view:    newPresenter(&buffer, Terminal{Width: 200}, "never", true),
				details: details,
			}
			output.Write([]byte("routine\x1b[2J\npartial"))
			if (buffer.Len() > 0) != details {
				t.Fatalf("streaming with details=%v: %q", details, &buffer)
			}
			output.flush(failed)
			if (buffer.Len() > 0) != (details || failed) {
				t.Fatalf("details=%v failed=%v: %q", details, failed, &buffer)
			}
			if strings.Contains(buffer.String(), "\x1b") {
				t.Fatal("unescaped controls")
			}
		}
	}
}

func TestInitializerTailAndReset(t *testing.T) {
	var buffer bytes.Buffer
	output := initializerOutput{view: newPresenter(&buffer, Terminal{Width: 200}, "never", true)}
	output.Write([]byte(strings.Repeat("old line\n", initializerTailBytes)))
	output.Write([]byte("failure tail\n"))
	if len(output.pending) > initializerTailBytes {
		t.Fatal("unbounded capture")
	}
	output.flush(true)
	if !strings.Contains(buffer.String(), "Earlier output omitted") || !strings.Contains(buffer.String(), "failure tail") {
		t.Fatal("missing tail or truncation notice")
	}
	buffer.Reset()
	output.Write([]byte("successful log\n"))
	output.flush(false)
	output.Write([]byte("next failure\n"))
	output.flush(true)
	if strings.Contains(buffer.String(), "successful log") || strings.Contains(buffer.String(), "omitted") {
		t.Fatal("previous initializer output leaked")
	}
}

func TestInitializerTailDropsTruncatedLine(t *testing.T) {
	for _, chunks := range [][]string{
		{strings.Repeat("é", initializerTailBytes) + "\nretained line\n"},
		{strings.Repeat("é", initializerTailBytes), "continued line\nretained line\n"},
		{strings.Repeat("é", initializerTailBytes)},
	} {
		var buffer bytes.Buffer
		output := initializerOutput{view: newPresenter(&buffer, Terminal{Width: 200}, "never", true)}
		for _, chunk := range chunks {
			output.Write([]byte(chunk))
		}

		output.flush(true)
		got := buffer.String()
		if !strings.Contains(got, "Earlier output omitted") {
			t.Fatal("missing truncation notice")
		}

		if strings.ContainsAny(got, "é�") || strings.Contains(got, "continued line") {
			t.Fatalf("printed truncated line: %q", got)
		}

		if strings.Contains(got, "retained line") != strings.Contains(strings.Join(chunks, ""), "retained line") {
			t.Fatalf("lost complete line: %q", got)
		}
	}
}
