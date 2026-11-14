package processcommand

import (
	"strings"
	"testing"
)

func TestBatchCommandLine(t *testing.T) {
	line, err := batchCommandLine(`C:\tools & work\runner.CmD`, []string{"", `a & b | c > d < e (f) ^ !`, `%PATH%`, `quoted"value`, `tail\`, "日本語"})
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{`/d /e:on /v:off /s /c ""C:\tools & work\runner.CmD"`, ` ""`, ` "a & b | c > d < e (f) ^ !"`, ` "%%cd:~,%PATH%%cd:~,%"`, ` "quoted""value"`, ` "tail\\"`, ` "日本語"`} {
		if !strings.Contains(line, want) {
			t.Fatalf("command line %q lacks %q", line, want)
		}
	}

	for _, arg := range []string{"line\nbreak", "carriage\rreturn", "nul\x00"} {
		if _, err := batchCommandLine(`C:\runner.cmd`, []string{arg}); err == nil {
			t.Fatalf("accepted truncating argument %q", arg)
		}
	}

	for _, path := range []string{`C:\%PATH%\runner.cmd`, `C:\caret^\runner.cmd`, "C:\\bad\n\\runner.cmd"} {
		if _, err := batchCommandLine(path, nil); err == nil {
			t.Fatalf("accepted ambiguous script path %q", path)
		}
	}
}
